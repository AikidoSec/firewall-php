import requests
import time
import sys
from testlib import *

'''
1. Sets up the allowed IP address config for route '/test'. Checks that requests are blocked.
2. Changes the config to remote the allowed IP address. Checks that requests are passing.
3. Changes the config again to enable allowed IP address. Checks that requests are blocked.
'''


def run_test():
    assert wait_until(lambda: php_server_get("/test", headers={"User-Agent": "1234googlebot1234"}).status_code == 403, 20) is not None
    response = php_server_get("/test", headers={"User-Agent": "1234googlebot1234"})
    assert_response_code_is(response, 403)
    assert_response_header_contains(response, "Content-Type", "text")
    assert_response_body_contains(response, "You are not allowed to access this resource because you have been identified as a bot.")

    apply_config("change_config_remove_tor_blocked_ua.json")
        
    response = php_server_get("/test", headers={"User-Agent": "1234googlebot1234"})
    assert_response_code_is(response, 200)
    assert_response_body_contains(response, "Something")
    
    apply_config("start_config.json")
        
    response = php_server_get("/test", headers={"User-Agent": "1234googlebot1234"})
    assert_response_code_is(response, 403)
    assert_response_header_contains(response, "Content-Type", "text")
    assert_response_body_contains(response, "You are not allowed to access this resource because you have been identified as a bot.")
    
    
if __name__ == "__main__":
    load_test_args()
    run_test()
