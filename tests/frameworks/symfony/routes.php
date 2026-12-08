<?php

use Symfony\Component\Routing\Route;
use Symfony\Component\Routing\RouteCollection;

$routes = new RouteCollection();
$routes->add('record', new Route('/records/{id}', methods: ['PATCH']));
$routes->add('entry', new Route('/entries/{key}', methods: ['GET']));
$routes->add('echo_value', new Route('/echo/{value}', methods: ['GET']));
$routes->add('pair', new Route('/pairs/{left}-{right}', host: '{tenant}.example.test', methods: ['GET']));
$routes->add('status', new Route('/status/200', methods: ['GET']));

return $routes;
