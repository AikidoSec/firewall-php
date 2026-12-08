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
        for method, prefix, route, param in [("PATCH", "/records/", "record", "id"), ("GET", "/entries/", "entry", "key")]:
            for value in personal_numbers:
                response = requests.request(method, base + prefix + value, headers=headers, timeout=5)
                response.raise_for_status()
                assert response.json() == {"_route": route, param: value}, (matcher, prefix, response.text)
        assert requests.get(base + "/echo/echo", headers=headers, timeout=5).json()["_route"] == "echo_value"
        assert requests.get(base + "/status/200", headers=headers, timeout=5).json() == {"_route": "status"}
        assert requests.get(base + "/list", headers=headers, timeout=5).json() == {"_route": "list", "page": "first"}
        localized = requests.get(base + "/fr/liste", headers=headers, timeout=5).json()
        assert localized == {"_route": "list", "_locale": "fr", "page": "first"}
        pair = requests.get(base + "/pairs/a-a", headers={**headers, "Host": "a.example.test"}, timeout=5)
        assert pair.json()["_route"] == "pair"

    requests.get(base + "/archive/123", timeout=5).raise_for_status()
    heartbeat, = wait_for_reports(1, timeout=70)
    assert heartbeat["type"] == "heartbeat"
    routes = sorted((r["method"], r["path"], r["hits"]) for r in heartbeat["routes"])
    assert routes == [
        ("GET", "/archive/:number", 1),
        ("GET", "/echo/:value", 2),
        ("GET", "/entries/:key", 2 * len(personal_numbers)),
        ("GET", "/fr/liste/:page", 2),
        ("GET", "/list/:page", 2),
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
