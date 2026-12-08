<?php

use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Routing\Exception\ResourceNotFoundException;
use Symfony\Component\Routing\Matcher\CompiledUrlMatcher;
use Symfony\Component\Routing\Matcher\UrlMatcher;
use Symfony\Component\Routing\RequestContext;

$fixture = dirname(__DIR__, 2).'/frameworks/symfony';
require_once $fixture.'/vendor/autoload.php';
$request = Request::createFromGlobals();
$context = (new RequestContext())->fromRequest($request);
try {
    if ($request->headers->get('X-Matcher') === 'compiled') {
        $matcher = new CompiledUrlMatcher(require $fixture.'/compiled.php', $context);
        if ($request->isMethod('GET')) {
            $matcher->match('/status/200');
        }
        $match = $matcher->matchRequest($request);
    } else {
        $matcher = new UrlMatcher(require $fixture.'/routes.php', $context);
        $match = $matcher->match($request->getPathInfo());
    }
    header('Content-Type: application/json');
    echo json_encode($match, JSON_THROW_ON_ERROR);
} catch (ResourceNotFoundException $e) {
    echo 'fallback';
}
