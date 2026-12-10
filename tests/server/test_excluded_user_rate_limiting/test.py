from testlib import *

'''
1. Sets up the rate limiting config to 5 requests / minute for route '/' and excludes user "excluded-user".
2. Sends 20 requests as "excluded-user". Checks that none of them are rate limited.
3. Sends 5 requests as "normal-user". Checks that they are not rate limited.
4. Sends 5 more requests as "normal-user". Checks that they are all rate limited.
5. Sends another request as "excluded-user". Checks that it is still not rate limited.
'''

def run_test():
    for _ in range(20):
        response = php_server_post("/", {"user": "excluded-user"})
        assert_response_code_is(response, 200)
        assert_response_body_contains(response, "Request successful")

    for _ in range(5):
        response = php_server_post("/", {"user": "normal-user"})
        assert_response_code_is(response, 200)
        assert_response_body_contains(response, "Request successful")

    for _ in range(5):
        response = php_server_post("/", {"user": "normal-user"})
        assert_response_code_is(response, 429)
        assert_response_body_contains(response, "Rate limit exceeded")

    response = php_server_post("/", {"user": "excluded-user"})
    assert_response_code_is(response, 200)
    assert_response_body_contains(response, "Request successful")


if __name__ == "__main__":
    load_test_args()
    run_test()
