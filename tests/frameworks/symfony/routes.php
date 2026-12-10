<?php

use Symfony\Component\Routing\Route;
use Symfony\Component\Routing\RouteCollection;

$routes = new RouteCollection();
$routes->add('record', new Route('/records/{id}', methods: ['PATCH']));
$routes->add('entry', new Route('/entries/{key}', methods: ['GET']));
$routes->add('echo_value', new Route('/echo/{value}', methods: ['GET']));
$routes->add('pair', new Route('/pairs/{left}-{right}', host: '{tenant}.example.test', methods: ['GET']));
$routes->add('status', new Route('/status/200', methods: ['GET']));
$routes->add('list', new Route('/list/{page}', defaults: ['page' => 'first']));
$routes->add('list.fr', new Route('/fr/liste/{page}', defaults: ['_canonical_route' => 'list', '_locale' => 'fr', 'page' => 'first']));

return $routes;
