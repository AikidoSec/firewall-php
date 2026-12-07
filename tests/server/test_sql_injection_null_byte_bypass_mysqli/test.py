import requests
import time
import sys
from testlib import *

def check_null_byte_sqli_blocked(response_code, response_body, event_id, expected_json):
    response = php_server_post("/testDetection", {"userId": "1\x00 OR 1=1"})
    assert_response_code_is(response, response_code)
    assert_response_body_contains(response, response_body)

    reports = wait_for_reports(event_id)
    assert_event_contains_subset_file(reports[-1], expected_json)

def run_test():
    check_null_byte_sqli_blocked(500, "", 1, "expect_detection_blocked.json")

if __name__ == "__main__":
    load_test_args()
    run_test()
