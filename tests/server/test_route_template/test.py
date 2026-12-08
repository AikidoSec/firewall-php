import json

import requests

from testlib import get_php_port, load_test_args, wait_for_reports


def run_test():
    personal_numbers = [
        "000000000001", "00000000-0002", "000000-0003", "00000000+0004",
        "00000000-M005", "00000000-K006", "00000000-X007",
    ]
    base = f"http://localhost:{get_php_port()}"
    for method, prefix in [("PATCH", "/records/"), ("GET", "/entries/")]:
        for value in personal_numbers:
            response = requests.request(method, base + prefix + value, timeout=5)
            assert response.status_code == 200, (method, prefix, response.text)

    requests.get(base + "/archive/123", timeout=5).raise_for_status()
    heartbeat, = wait_for_reports(1, timeout=70)
    assert heartbeat["type"] == "heartbeat"
    routes = sorted((r["method"], r["path"], r["hits"]) for r in heartbeat["routes"])
    assert routes == [
        ("GET", "/archive/:number", 1),
        ("GET", "/entries/:key", len(personal_numbers)),
        ("PATCH", "/records/:id", len(personal_numbers)),
    ], routes
    report = json.dumps(heartbeat)
    for value in personal_numbers:
        assert value not in report, value


if __name__ == "__main__":
    load_test_args()
    run_test()
