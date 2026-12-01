FROM python:3.12-slim

WORKDIR /app
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt
COPY main.py ./
COPY internal ./internal
COPY scripts ./scripts

RUN useradd --system --uid 10001 mlservice
USER mlservice

EXPOSE 8100
# The feature pipeline only reads the canonical event spool, so the container
# never needs a writable layer beyond /tmp.
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8100"]
