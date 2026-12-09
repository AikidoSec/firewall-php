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
    assert wait_until(lambda: php_server_get("/test", headers={"X-Forwarded-For": "192.42.116.197"}).status_code == 403, 20) is not None
    response = php_server_get("/test", headers={"X-Forwarded-For": "192.42.116.197"})
    assert_response_code_is(response, 403)
    assert_response_header_contains(response, "Content-Type", "text")
    assert_response_body_contains(response, "Your ip (192.42.116.197) is blocked due to: tor usage!")

    apply_config("change_config_remove_tor_blocked_ips.json")
        
    response = php_server_get("/test", headers={"X-Forwarded-For": "192.42.116.197"})
    assert_response_code_is(response, 200)
    assert_response_body_contains(response, "Something")
    
    apply_config("start_config.json")
        
    response = php_server_get("/test", headers={"X-Forwarded-For": "192.42.116.197"})
    assert_response_code_is(response, 403)
    assert_response_header_contains(response, "Content-Type", "text")
    assert_response_body_contains(response, "Your ip (192.42.116.197) is blocked due to: tor usage!")
    
    
if __name__ == "__main__":
    load_test_args()
    run_test()
