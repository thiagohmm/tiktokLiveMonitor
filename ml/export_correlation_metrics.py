#!/usr/bin/env python3
"""Inspeciona métricas e importância de features do Random Forest de correlação.

Lê apenas vetores numéricos e snapshots agregados de correlation_models e
correlation_samples (nenhum dado pessoal / PII existe nessas tabelas).

Uso:
  DATABASE_URL=postgres://... python3 ml/export_correlation_metrics.py
  DATABASE_URL=postgres://... python3 ml/export_correlation_metrics.py --org <org_id>
"""

from __future__ import annotations

import argparse
import json
import os
import sys

FEATURE_NAMES = [
    "same_uid",
    "exact_nick_no_uid",
    "whole_word_nick_mention",
    "is_follower",
    "delta_from_streak_start_sec",
    "abs_delta_from_settle_sec",
    "is_post_gift_followup",
    "donor_msg_count_window",
    "recency_rank_for_author",
    "min_gap_to_sibling_msg_sec",
    "has_question_mark",
    "starts_interrogative",
    "has_interrogative_phrase",
    "has_request_imperative",
    "is_gift_meta_chatter",
    "is_greeting_or_laugh_noise",
    "clean_char_len",
    "word_count",
    "alpha_ratio",
    "gift_diamonds_log1p",
    "has_target_tag",
    "tag_semantic_match",
]


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description="Relatório do Random Forest de correlação por organização.")
    parser.add_argument("--org", default="", help="Filtra por org_id específico")
    args = parser.parse_args(argv)

    db_url = os.environ.get("DATABASE_URL", "").strip()
    if not db_url:
        print("Defina DATABASE_URL para consultar correlation_models/correlation_samples.", file=sys.stderr)
        return 1

    import psycopg

    with psycopg.connect(db_url) as conn:
        with conn.cursor() as cur:
            if args.org:
                cur.execute(
                    """
                    SELECT org_id, feature_version, sample_count, group_count, top1_accuracy, model_json, updated_at
                    FROM correlation_models WHERE org_id = %s
                    """,
                    (args.org,),
                )
            else:
                cur.execute(
                    """
                    SELECT org_id, feature_version, sample_count, group_count, top1_accuracy, model_json, updated_at
                    FROM correlation_models ORDER BY updated_at DESC
                    """
                )
            rows = cur.fetchall()
            if not rows:
                print("Nenhum modelo treinado persistido em correlation_models ainda (usando modelo semente).")
                return 0

            for org_id, fver, samples, groups, acc, model_raw, updated_at in rows:
                payload = json.loads(model_raw)
                importances = payload.get("featureImportances") or []
                ranked = sorted(
                    enumerate(importances),
                    key=lambda pair: pair[1],
                    reverse=True,
                )[:8]
                print(f"=== Organização {org_id} ===")
                print(f"  FeatureVersion : {fver}")
                print(f"  Grupos/Amostras: {groups} grupos ({samples} amostras)")
                print(f"  Top-1 Accuracy : {acc:.2%}")
                print(f"  Atualizado em  : {updated_at.isoformat()}")
                print("  Top Features   :")
                for idx, val in ranked:
                    name = FEATURE_NAMES[idx] if idx < len(FEATURE_NAMES) else f"f_{idx}"
                    print(f"    - {name:28s}: {val:.4f}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
