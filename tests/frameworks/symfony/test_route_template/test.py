import json

import requests

from testlib import get_php_port, load_test_args, wait_for_reports


def run_test():
    personal_numbers = [
        "000000000001", "00000000-0002", "000000-0003", "00000000+0004",
        "00000000-M005", "00000000-K006", "00000000-X007",
    ]
    base = f"http://localhost:{get_php_port()}"
    for matcher in ["plain", "compiled"]:
        headers = {"X-Matcher": matcher}
        for method, prefix, route in [("PATCH", "/records/", "record"), ("GET", "/entries/", "entry")]:
            for value in personal_numbers:
                response = requests.request(method, base + prefix + value, headers=headers, timeout=5)
                response.raise_for_status()
                assert response.text == route, (matcher, prefix, response.text)
        assert requests.get(base + "/echo/echo", headers=headers, timeout=5).text == "echo_value"
        assert requests.get(base + "/status/200", headers=headers, timeout=5).text == "status"
        pair = requests.get(base + "/pairs/a-a", headers={**headers, "Host": "a.example.test"}, timeout=5)
        assert pair.text == "pair"

    requests.get(base + "/archive/123", timeout=5).raise_for_status()
    heartbeat, = wait_for_reports(1, timeout=70)
    assert heartbeat["type"] == "heartbeat"
    routes = sorted((r["method"], r["path"], r["hits"]) for r in heartbeat["routes"])
    assert routes == [
        ("GET", "/archive/:number", 1),
        ("GET", "/echo/:value", 2),
        ("GET", "/entries/:key", 2 * len(personal_numbers)),
        ("GET", "/pairs/:left-:right", 2),
        ("GET", "/status/200", 2),
        ("PATCH", "/records/:id", 2 * len(personal_numbers)),
    ], routes
    report = json.dumps(heartbeat)
    for value in personal_numbers:
        assert value not in report, value


if __name__ == "__main__":
    load_test_args()
    run_test()
