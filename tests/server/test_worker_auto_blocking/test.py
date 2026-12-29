from testlib import assert_response_body_contains, assert_response_code_is, load_test_args, php_server_get


def run_test():
    for headers, reason in [
        ({"X-Forwarded-For": "76.54.32.21"}, "geo restrictions"),
        ({"User-Agent": "Googlebot"}, "identified as a bot"),
    ]:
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

    assert_response_code_is(php_server_get("/"), 200)
    blocked = php_server_get("/posts/aikido-123", headers={"X-Forwarded-For": "1.1.1.1"})
    assert_response_code_is(blocked, 403)
    assert_response_body_contains(blocked, "not allowed by config to access this endpoint")
    allowed = php_server_get("/posts/aikido-123", headers={"X-Forwarded-For": "8.8.8.8"})
    assert_response_code_is(allowed, 200)

    headers = {"X-Forwarded-For": "9.9.9.9"}
    assert_response_code_is(php_server_get("/", headers=headers), 200)
    switched = php_server_get("/switch", headers=headers)
    assert_response_code_is(switched, 403)
    assert_response_body_contains(switched, "site B policy")
    assert_response_code_is(php_server_get("/", headers=headers), 200)


if __name__ == "__main__":
    load_test_args()
    run_test()
