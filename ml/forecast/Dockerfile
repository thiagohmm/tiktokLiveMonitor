FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /app

COPY forecast/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt \
    && find /usr/local/lib/python3.12/site-packages -type d \( -name "__pycache__" -o -name "tests" -o -name "test" \) -prune -exec rm -rf {} + \
    && find /usr/local/lib/python3.12/site-packages -type f \( -name "*.pyc" -o -name "*.pyo" \) -delete \
    && rm -rf /root/.cache /tmp/*

COPY series.py forecast/infer.py ./

CMD ["python", "-u", "infer.py"]
