#!/usr/bin/env bash
# P5 QA stand-in for the registration interpreter (TF-GE cases): records how it was called, never
# runs the real script. QA_GE_LOG is set by the harness; GE_STUB_EXIT chooses the exit code.
{
  echo "CALL"
  echo "PWD=$PWD"
  for a in "$@"; do echo "ARG=$a"; done
  env | grep '^GE_' | sort
} >>"${QA_GE_LOG:?QA_GE_LOG not set}"
echo "fake registration stderr" >&2
exit "${GE_STUB_EXIT:-0}"
