import requests
import time
import sys
from testlib import *


def generate_domains():
    generated_domains = []
    for i in range(2100):
        domain = f"domain{i}"
        generated_domains.append(domain)
    return generated_domains


def run_test():
    generated_domains = generate_domains()
    for domain in generated_domains:
        response = php_server_get(f"/?domain={domain}")
        assert_response_code_is(response, 200)
    
    heartbeat, = wait_for_reports(1, timeout=310)

    domains = [d["hostname"] for d in heartbeat["hostnames"]]
    assert len(domains) == 2000, f"Expected 2000 domains, got {len(domains)}"
    assert generated_domains[0] + ".com" not in domains, f"Domain {generated_domains[0]} should not be in reported domains"
    assert generated_domains[-1] + ".com" in domains, f"Domain {generated_domains[-1]} should be in reported domains"

    
if __name__ == "__main__":
    load_test_args()
    run_test()
