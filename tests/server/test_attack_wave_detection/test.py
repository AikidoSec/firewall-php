import requests
import time
import sys
from testlib import *

'''
1. Send 15 requests with web-scanner paths or queries to the server.
2. Wait for the detection event and validate it.
3. Send 15 requests with the same IP, no new event should be sent (only one event should be sent per IP in 20 minutes window).
4. Send 15 requests with a new IP, a new event should be sent (different IP).
5. Repeat steps 3 and 4 for a new IP.
'''


paths = [
    "/path/?test=' or '1'='1",
    "/path/?test=1: SELECT * FROM users WHERE '1'='1'",
    "/path/?test=', information_schema.tables",
    "/path/?test=1' sleep(5)",
    "/path/?test=WAITFOR DELAY 1",
    "/path/?test=../etc/passwd",
     "/etc/passwd"
]

def get_random_path():
    return random.choice(paths)

def run_test():
    for i in range(15):
        _ = php_server_get(paths[i % len(paths)], headers={"X-Forwarded-For": "5.8.19.22"})

    wave, = wait_for_reports(1)
    assert_event_contains_subset_file(wave, "expect_wave_detection.json")
    assert "samples" in wave["attack"]["metadata"], "Samples not found in metadata"
    assert isinstance(wave["attack"]["metadata"]["samples"], str), "Samples is not a string"
    
    # len of samples should be len of paths
    samples = wave["attack"]["metadata"]["samples"]
    samples = json.loads(samples)
    assert len(samples) == len(paths), f"Expected {len(paths)} samples, got {len(samples)}"
   
   # check that all paths are in the samples
    for i in range(len(paths)):
        assert samples[i]["method"] == "GET"
        found = False
        encoded_path = paths[i].replace(" ", "%20")
        url = f"http://localhost:{get_php_port()}{encoded_path}"
        for sample in samples:
            if sample["url"] == url:
                found = True
                break
        assert found == True, f"Url {url} not found in samples {json.dumps(samples)}"


    time.sleep(70)

    for i in range(15):
        _ = php_server_get(get_random_path(), headers={"X-Forwarded-For": "5.8.19.22"})
    mock_server_wait_for_new_events(5)
    
    wait_for_reports(1) # no new event should be sent (same IP)

    for i in range(15):
        _ = php_server_get(get_random_path(), headers={"X-Forwarded-For": "5.8.19.23"})
    reports = wait_for_reports(2) # new event should be sent (new IP)
    assert_event_contains_subset_file(reports[1], "expect_wave_detection_2.json")

    for i in range(15):
        _ = php_server_get(get_random_path(), headers={"X-Forwarded-For": "5.8.19.23"})
    mock_server_wait_for_new_events(5)
    
    wait_for_reports(2) # no new event should be sent (same IP)

    # don't report attack wave detection for bypassed IPs
    for i in range(15):
        _ = php_server_get(get_random_path(), headers={"X-Forwarded-For": "5.8.19.24"})
    mock_server_wait_for_new_events(5)
    
    wait_for_reports(2) # no new event should be sent (IP is bypassed)


if __name__ == "__main__":
    load_test_args()
    run_test()
