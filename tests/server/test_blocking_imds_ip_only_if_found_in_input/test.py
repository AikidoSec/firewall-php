import requests
import time
import sys
from testlib import *


def run_test():        
    response = php_server_post("/", {})
    assert_response_code_is(response, 200)
    assert_response_body_contains(response, "test_instance_id")
    
    wait_for_reports(0)
    
    response = php_server_post("/", {"url": "169.254.169.254"})
    assert_response_code_is(response, 500)
    
    detection, = wait_for_reports(1)
    assert_event_contains_subset_file(detection, "expect_detection_blocked.json")
        
if __name__ == "__main__":
    load_test_args()
    run_test()
