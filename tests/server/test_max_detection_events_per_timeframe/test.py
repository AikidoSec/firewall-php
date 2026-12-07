import requests
import time
import sys
from testlib import *

'''
1. Sets up a simple config and env AIKIDO_BLOCK=1.
2. Sends 200 attack requests to a route, that will cause sending a detection event.
3. Checks that there are no more than 100 detection events submited.
'''

def run_test():
    for _ in range(110):
        response = php_server_post("/testDetection", {"folder": "../../../.."})
        assert_response_code_is(response, 500)
        time.sleep(0.2)
        
    time.sleep(5)
        
    reports = wait_for_reports(100)
    for e in reports:
        assert_event_contains_subset("__root", e, {"type": "detected_attack"})

    
if __name__ == "__main__":
    load_test_args()
    run_test()
