import subprocess
import time

from testlib import assert_response_code_is, load_test_args, php_server_get


def request():
    response = php_server_get('/')
    assert_response_code_is(response, 200)
    result = response.json()
    assert result['aikido'], result
    return result


def run_test():
    first = request()
    if first['sapi'] != 'apache2handler' or not first['zts']:
        print('Skipping: requires Apache mod_php with ZTS')
        return

    modules = subprocess.check_output(['apache2ctl', '-M'], text=True, stderr=subprocess.DEVNULL)
    assert 'mpm_event_module' in modules, modules

    with open('/var/log/apache2/error.log') as log:
        log.seek(0, 2)
        subprocess.run(['apache2ctl', 'graceful'], check=True)
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            if request()['pid'] != first['pid']:
                break
            time.sleep(0.1)
        else:
            raise AssertionError('Apache did not replace the worker after graceful restart')

        time.sleep(3)
        errors = log.read()
        assert 'AH00052' not in errors, errors[-2000:]


if __name__ == '__main__':
    load_test_args()
    run_test()
