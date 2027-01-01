.PHONY: setup generate lint run clean

PYTHON ?= python3
VENV ?= .venv
VENV_PYTHON := $(VENV)/bin/python
VENV_STAMP := $(VENV)/.installed
# Install the runtime from this repository so the example runs current sources.
# Outside the repository, set RUNTIME=protoc-gen-mcp-runtime to use PyPI.
RUNTIME ?= ../../runtime/python

$(VENV_PYTHON):
	$(PYTHON) -m venv $(VENV)

$(VENV_STAMP): pyproject.toml $(wildcard $(RUNTIME)/pyproject.toml) | $(VENV_PYTHON)
	$(VENV_PYTHON) -m pip install --upgrade pip
	$(VENV_PYTHON) -m pip install $(RUNTIME) -e .
	touch $(VENV_STAMP)

setup: $(VENV_STAMP)

generate:
	easyp mod download
	easyp generate
	rm -rf google

lint:
	easyp mod download
	easyp lint

run: setup
	$(VENV_PYTHON) server.py

clean:
	rm -rf .venv google
