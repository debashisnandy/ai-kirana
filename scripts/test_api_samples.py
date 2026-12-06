"""Offline tests for the public P21 demo and upload tooling."""
import datetime as dt
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock

from api_samples import ApiFailure, Gateway, IST, one_record, samples


def contract(name):
    root = Path(__file__).resolve().parents[1]
    return json.loads((root / "backend/internal/contract/v4/examples" / f"{name}.json").read_text())


class ContractTest(unittest.TestCase):
    def setUp(self):
        self.gateway = Gateway("https://api.example.test", "owner-token", "shop-demo01")

    def test_upload_sends_raw_bytes_without_owner_header(self):
        create = contract("r01-create-upload")
        complete = contract("r03-complete-upload")
        self.gateway.request = Mock(side_effect=[(201, create["response"]), (200, None), (201, complete["response"])])
        with tempfile.TemporaryDirectory() as tmp:
            audio = Path(tmp) / "example.mp3"
            audio.write_bytes(b"sample bytes")
            self.gateway.upload(audio, "dev-01", 0, dt.datetime(2026, 12, 6, 10, tzinfo=IST))
        first, put, last = (call.args for call in self.gateway.request.call_args_list)
        metadata = json.loads(first[3])
        self.assertEqual(metadata["sizeBytes"], len(b"sample bytes"))
        self.assertEqual(len(metadata["checksum"]), 64)
        self.assertRegex(metadata["clientChunkId"], r"^[A-Za-z0-9_-]{1,64}$")
        self.assertEqual(first[4]["Authorization"], "Bearer owner-token")
        self.assertEqual(put[1:5], ("PUT", create["response"]["url"], b"sample bytes", create["response"]["headers"]))
        self.assertNotIn("Authorization", put[4])
        self.assertEqual(last[2], "https://api.example.test/v1/uploads/upl-0001/complete")

    def test_duplicate_does_not_put_again(self):
        duplicate = contract("r02-create-upload-duplicate")
        self.gateway.request = Mock(return_value=(200, duplicate["response"]))
        with tempfile.TemporaryDirectory() as tmp:
            audio = Path(tmp) / "example.mp3"
            audio.write_bytes(b"sample bytes")
            self.gateway.upload(audio, "dev-01", 0, dt.datetime(2026, 12, 6, 10, tzinfo=IST))
        self.assertEqual(self.gateway.request.call_count, 1)

    def test_completion_requires_a_valid_acknowledgement(self):
        create = contract("r01-create-upload")
        self.gateway.request = Mock(side_effect=[(201, create["response"]), (200, None), (201, {})])
        with tempfile.TemporaryDirectory() as tmp:
            audio = Path(tmp) / "example.mp3"
            audio.write_bytes(b"sample bytes")
            with self.assertRaisesRegex(ApiFailure, "missing acknowledgement"):
                self.gateway.upload(audio, "dev-01", 0, dt.datetime(2026, 12, 6, 10, tzinfo=IST))

    def test_demo_never_guesses_between_two_identical_matches(self):
        row = {"spokenName": "শ্যাম", "type": "PAYMENT", "amount": 40, "excerpt": "শ্যাম 40 টাকা দিল"}
        self.assertIs(one_record([row], "Shyam", "PAYMENT", 40), row)
        self.assertIsNone(one_record([row, {**row}], "Shyam", "PAYMENT", 40))
        self.assertIsNone(one_record([{**row, "excerpt": ""}], "Shyam", "PAYMENT", 40))

    def test_failed_processing_returns_failure_but_prints_original_json_shape(self):
        api = Mock()
        api.process.return_value = {"state": "FAILED"}
        api.records.return_value = {"date": "2026-12-06", "job": {"state": "FAILED"},
                                    "sessions": [], "khata": [], "demand": [], "feedback": []}
        from contextlib import redirect_stdout
        from io import StringIO

        stream = StringIO()
        with redirect_stdout(stream):
            self.assertEqual(samples(api, [Path("sample.mp3")], dt.date(2026, 12, 6)), 1)
        self.assertEqual(list(json.loads(stream.getvalue())), ["date", "job", "sessions", "khata", "demand", "feedback"])
