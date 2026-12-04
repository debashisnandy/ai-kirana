# Galla Assistant agent (Gemini Enterprise, ADK). Target "test" runs the offline test suite.
FROM python:3.12-slim AS base
WORKDIR /agent
ENV PIP_NO_CACHE_DIR=1 PYTHONDONTWRITEBYTECODE=1
COPY requirements.txt ./
RUN pip install -r requirements.txt

FROM base AS test
COPY requirements-dev.txt ./
RUN pip install -r requirements-dev.txt
COPY . .
CMD ["sh", "-c", "ruff check . && pytest -q"]
