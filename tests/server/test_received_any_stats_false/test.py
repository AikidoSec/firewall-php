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
    started, = wait_for_events(1)
    assert started["type"] == "started"
    assert "supportedFeatures" not in started["agent"]
    assert sorted(started["supportedFeatures"]) == [
        "ai_monitoring",
        "packages",
        "rate_limit_user_exclusions",
        "request_count_exclusions",
        "sidequest",
        "wildcard_outbound_domains",
    ]
    
    heartbeat, = wait_for_reports(1, timeout=70)
    assert "supportedFeatures" not in heartbeat
    assert "supportedFeatures" not in heartbeat["agent"]
    assert_event_contains_subset("__root", heartbeat, {"type": "heartbeat" })
    
if __name__ == "__main__":
    load_test_args()
    run_test()
