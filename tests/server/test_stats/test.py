import requests
import time
import sys
from testlib import *

'''
1. Sets up a simple config.
2. Sends multiple requests to different routes.
3. Waits for the heartbeat event and validates the stats.
'''

routes = {
    "/",
    "/test",
    "/api/123"
}

def run_test():
    for route in routes:
        for nr_requests in range(10):
            response = php_server_get(route)
            assert_response_code_is(response, 200)
    
    heartbeat, = wait_for_reports(1, timeout=70)
    assert_event_contains_subset_file(heartbeat, "expect_stats.json")
    
if __name__ == "__main__":
    load_test_args()
    run_test()
