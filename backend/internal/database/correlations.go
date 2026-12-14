package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

// maxStoredCorrelationSamplesPerOrg bounds historical storage per organization
// (~5000 groups ≈ 15000 rows ≈ < 3 MB) while retaining months of cross-live learning.
const maxStoredCorrelationSamplesPerOrg = 15000

// SaveCorrelationFeedbackBatch commits one gift group's labeled feature vectors
// atomically for orgID (upserting if the operator changed their mind on the same
// gift) and returns the total number of distinct labeled groups stored for the org.
func (db *DB) SaveCorrelationFeedbackBatch(orgID, groupID, source string, samples []model.CorrelationSample) (int, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return 0, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" || len(samples) == 0 {
		return 0, model.ErrInvalidID
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	tx, err := db.conn.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin correlation feedback tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	featureVersion := samples[0].FeatureVersion
	// Replace previous labels for this exact (org_id, feature_version, group_id)
	// so switching from confirm -> select or reject updates ground truth cleanly
	// without touching older feature versions.
	if _, err := tx.Exec(
		db.bind("DELETE FROM correlation_samples WHERE org_id = ? AND feature_version = ? AND group_id = ?"),
		orgID, featureVersion, groupID,
	); err != nil {
		return 0, fmt.Errorf("clear previous group samples: %w", err)
	}

	insertStmt := db.bind(`
		INSERT INTO correlation_samples
			(org_id, group_id, candidate_slot, feature_version, features_json, label, source)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	for _, s := range samples {
		lbl := 0
		if s.Label == 1 {
			lbl = 1
		}
		rawFeat, err := json.Marshal(s.Features)
		if err != nil {
			return 0, fmt.Errorf("marshal sample features: %w", err)
		}
		src := strings.TrimSpace(s.Source)
		if src == "" {
			src = source
		}
		if _, err := tx.Exec(insertStmt, orgID, groupID, s.CandidateSlot, s.FeatureVersion, string(rawFeat), lbl, src); err != nil {
			return 0, fmt.Errorf("insert correlation sample: %w", err)
		}
	}

	// Sliding retention window per (organization, feature_version): prune oldest
	// rows only beyond 15,000 while preserving historical feature versions.
	if _, err := tx.Exec(db.bind(`
		DELETE FROM correlation_samples
		WHERE org_id = ? AND feature_version = ? AND id NOT IN (
			SELECT id FROM correlation_samples
			WHERE org_id = ? AND feature_version = ?
			ORDER BY id DESC
			LIMIT ?
		)
	`), orgID, featureVersion, orgID, featureVersion, maxStoredCorrelationSamplesPerOrg); err != nil {
		return 0, fmt.Errorf("prune old correlation samples: %w", err)
	}

	var totalGroups int
	if err := tx.QueryRow(
		db.bind("SELECT COUNT(DISTINCT group_id) FROM correlation_samples WHERE org_id = ? AND feature_version = ?"),
		orgID, featureVersion,
	).Scan(&totalGroups); err != nil {
		return 0, fmt.Errorf("count correlation groups: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit correlation feedback: %w", err)
	}
	return totalGroups, nil
}

// ListCorrelationSamples returns the newest `limit` training samples of orgID
// matching featureVersion, ordered oldest-to-newest for deterministic training.
func (db *DB) ListCorrelationSamples(orgID string, featureVersion, limit int) ([]model.CorrelationSample, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > maxStoredCorrelationSamplesPerOrg {
		limit = maxStoredCorrelationSamplesPerOrg
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	rows, err := db.query(`
		SELECT org_id, group_id, candidate_slot, feature_version, features_json, label, source, created_at
		FROM (
			SELECT id, org_id, group_id, candidate_slot, feature_version, features_json, label, source, created_at
			FROM correlation_samples
			WHERE org_id = ? AND feature_version = ?
			ORDER BY id DESC
			LIMIT ?
		) recent
		ORDER BY id ASC
	`, orgID, featureVersion, limit)
	if err != nil {
		return nil, fmt.Errorf("query correlation samples: %w", err)
	}
	defer closeRows(rows)

	out := make([]model.CorrelationSample, 0)
	for rows.Next() {
		var (
			s       model.CorrelationSample
			rawFeat string
			created time.Time
		)
		if err := rows.Scan(&s.OrgID, &s.GroupID, &s.CandidateSlot, &s.FeatureVersion, &rawFeat, &s.Label, &s.Source, &created); err != nil {
			return nil, fmt.Errorf("scan correlation sample: %w", err)
		}
		if err := json.Unmarshal([]byte(rawFeat), &s.Features); err != nil {
			return nil, fmt.Errorf("unmarshal sample features: %w", err)
		}
		s.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, s)
	}
	return out, rows.Err()
}

// CountCorrelationGroups returns the number of distinct labeled gift groups stored for orgID.
func (db *DB) CountCorrelationGroups(orgID string, featureVersion int) (int, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return 0, err
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	var count int
	if err := db.queryRow(
		"SELECT COUNT(DISTINCT group_id) FROM correlation_samples WHERE org_id = ? AND feature_version = ?",
		orgID, featureVersion,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count correlation groups: %w", err)
	}
	return count, nil
}

// SaveCorrelationModel upserts the organization's trained Random Forest snapshot.
func (db *DB) SaveCorrelationModel(record model.CorrelationModelRecord) error {
	orgID, err := requireOrg(record.OrgID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(record.ModelJSON) == "" {
		return model.ErrInvalidID
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	_, err = db.exec(`
		INSERT INTO correlation_models
			(org_id, feature_version, sample_count, group_count, top1_accuracy, model_json, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (org_id, feature_version) DO UPDATE SET
			sample_count    = EXCLUDED.sample_count,
			group_count     = EXCLUDED.group_count,
			top1_accuracy   = EXCLUDED.top1_accuracy,
			model_json      = EXCLUDED.model_json,
			updated_at      = CURRENT_TIMESTAMP
	`, orgID, record.FeatureVersion, record.SampleCount, record.GroupCount, record.Top1Accuracy, record.ModelJSON)
	if err != nil {
		return fmt.Errorf("save correlation model: %w", err)
	}
	return nil
}

// GetCorrelationModel loads the persisted Random Forest snapshot of orgID when
// it matches featureVersion; returns (nil, nil) if none exists yet.
func (db *DB) GetCorrelationModel(orgID string, featureVersion int) (*model.CorrelationModelRecord, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	var (
		rec     model.CorrelationModelRecord
		updated time.Time
	)
	err = db.queryRow(`
		SELECT org_id, feature_version, sample_count, group_count, top1_accuracy, model_json, updated_at
		FROM correlation_models
		WHERE org_id = ? AND feature_version = ?
	`, orgID, featureVersion).Scan(
		&rec.OrgID, &rec.FeatureVersion, &rec.SampleCount, &rec.GroupCount, &rec.Top1Accuracy, &rec.ModelJSON, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get correlation model: %w", err)
	}
	rec.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return &rec, nil
}
