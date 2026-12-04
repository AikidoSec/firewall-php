from pathlib import Path
from tempfile import TemporaryDirectory
from testlib import *


def run_test():
    with TemporaryDirectory(dir=Path(__file__).resolve().parent) as fixture:
        root = Path(fixture)
        root.chmod(0o755)
        sites = [('a', True), ('b', False), ('c', True)]
        for site, trust_proxy in sites:
            (root / site / 'public').mkdir(parents=True)
            (root / site / '.env').write_text(f'AIKIDO_TRUST_PROXY={str(trust_proxy).lower()}\n')

        workers = {}
        for site, trust_proxy in sites * 4:
            response = php_server_get('/', headers={
                'X-Test-Root': str(root / site / 'public'),
                'X-Forwarded-For': '8.8.8.8',
            })
            assert_response_code_is(response, 200)
            result = response.json()
            if 'skip' in result:
                print(f"Skipping: {result['skip']}")
                return
            expected_ip = '8.8.8.8' if trust_proxy else result['remote']
            assert result['ip'] == expected_ip, f'Site {site}, trust proxy {trust_proxy}: {result}'
            workers.setdefault(result['worker'], set()).add(trust_proxy)

        assert any(len(values) == 2 for values in workers.values()), f'No worker switched proxy trust: {workers}'


if __name__ == '__main__':
    load_test_args()
    run_test()
