from testlib import assert_response_body_contains, assert_response_code_is, load_test_args, php_server_get, wait_for_reports


def run_test():
    blocked_cases = [
        ({"X-Forwarded-For": "76.54.32.21"}, "geo restrictions"),
        ({"X-Forwarded-For": "9.9.9.9", "User-Agent": "Googlebot"}, "identified as a bot"),
    ]
    for headers, reason in blocked_cases:
        first = php_server_get("/")
        assert_response_code_is(first, 200)
        if first.text == "skip":
            print("Skipping: requires FrankenPHP worker mode")
            return

        warm = php_server_get("/")
        assert_response_code_is(warm, 200)
        assert int(warm.text) == int(first.text) + 1, "Expected the same worker to handle both requests"

        blocked = php_server_get("/", headers=headers)
        assert_response_code_is(blocked, 403)
        assert_response_body_contains(blocked, reason)

    monitored = {"X-Forwarded-For": "1.1.1.1", "User-Agent": "MonitoredBot"}
    assert_response_code_is(php_server_get("/", headers=monitored), 200)
    blocked = php_server_get("/posts/aikido-123", headers=monitored)
    assert_response_code_is(blocked, 403)
    assert_response_body_contains(blocked, "not allowed by config to access this endpoint")
    allowed = php_server_get("/posts/aikido-123", headers={"X-Forwarded-For": "8.8.8.8", "User-Agent": "MonitoredBot"})
    assert_response_code_is(allowed, 200)

    for path in ["/private", "/posts/aikido-123"]:
        for headers, _ in blocked_cases:
            blocked = php_server_get(path, headers=headers)
            assert_response_code_is(blocked, 403)
            assert_response_body_contains(blocked, "not allowed by config to access this endpoint")

    heartbeat, = wait_for_reports(1, timeout=65)
    stats = heartbeat["stats"]
    assert stats["ipAddresses"]["breakdown"] == {"geoip/Russia;ru": 1, "monitored": 1}
    assert stats["userAgents"]["breakdown"] == {"Googlebot": 1, "MonitoredBot": 1}


if __name__ == "__main__":
    load_test_args()
    run_test()
