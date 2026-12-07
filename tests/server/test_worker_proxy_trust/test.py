from pathlib import Path
from tempfile import TemporaryDirectory
from testlib import *


def run_test():
    with TemporaryDirectory(dir=Path(__file__).resolve().parent) as fixture:
        root = Path(fixture)
        root.chmod(0o755)
        sites = [
            ('default', 'true', '9.9.9.9'),
            ('disabled', 'false', None),
            ('one-hop', '1', '9.9.9.9'),
            ('two-hops', '2', '8.8.8.8'),
            ('trusted-cidrs', '127.0.0.0/8,::1/128,9.9.9.0/24', '8.8.8.8'),
            ('untrusted-peer', '10.0.0.0/8', None),
            ('invalid', 'invalid', None),
        ]
        for site, trust_proxy, _ in sites:
            (root / site / 'public').mkdir(parents=True)
            (root / site / '.env').write_text(f'AIKIDO_TRUST_PROXY={trust_proxy}\n')

        workers = {}
        for site, trust_proxy, expected in sites * 3:
            response = php_server_get('/', headers={
                'X-Test-Root': str(root / site / 'public'),
                'X-Forwarded-For': '7.7.7.7, 8.8.8.8, 9.9.9.9',
            })
            assert_response_code_is(response, 200)
            result = response.json()
            if 'skip' in result:
                print(f"Skipping: {result['skip']}")
                return
            expected_ip = expected if expected is not None else result['remote']
            assert result['ip'] == expected_ip, f'Site {site}, trust proxy {trust_proxy}: {result}'
            workers.setdefault(result['worker'], set()).add(trust_proxy)

        assert any(len(values) > 1 for values in workers.values()), f'No worker switched proxy trust: {workers}'


if __name__ == '__main__':
    load_test_args()
    run_test()
