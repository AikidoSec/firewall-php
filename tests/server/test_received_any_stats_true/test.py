import requests
import time
import sys
from testlib import *

'''
1. Sets up receiveAnyStats to true.
2. Checks that the 'started' event is valid.
3. After 1 minute, verifies that the hearbeat events was not yet sent.
'''

def run_test():
    php_server_get("/")
    
    wait_for_reports(0)
    
    mock_server_wait_for_new_events(70)
    
    wait_for_reports(0)
    
if __name__ == "__main__":
    load_test_args()
    run_test()
