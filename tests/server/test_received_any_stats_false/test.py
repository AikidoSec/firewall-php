import requests
import time
import sys
from testlib import *

'''
1. Sets up receiveAnyStats to false.
2. Checks that the 'started' event is valid.
3. After 1 minute, checks that the heartbeat event was sent.
'''

def run_test():
    php_server_get("/")
    wait_for_reports(0)
    
    heartbeat, = wait_for_reports(1, timeout=70)
    assert_event_contains_subset("__root", heartbeat, {"type": "heartbeat" })
    
if __name__ == "__main__":
    load_test_args()
    run_test()
