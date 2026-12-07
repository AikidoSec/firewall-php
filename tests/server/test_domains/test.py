import requests
import time
import sys
from testlib import *

'''
1. Sets up a simple config.
2. Sends one request that will trigger multiple curl reuqests from php.
3. Waits for the heartbeat event and validates it.
'''

def run_test():
    response = php_server_get("/")
    assert_response_code_is(response, 200)
    
    heartbeat, = wait_for_reports(1, timeout=70)
    
    with open("expect_domains.json", 'r') as file:
        expected = json.load(file)
    
    if mock_server_get_platform_name() == "frankenphp":
        expected["hostnames"] = [h for h in expected["hostnames"] if h.get("hostname") != "127.0.0.1"]
    
    assert_event_contains_subset("__root", heartbeat, expected)
    
if __name__ == "__main__":
    load_test_args()
    run_test()
