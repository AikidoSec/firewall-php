<?php

use Symfony\Component\Routing\Matcher\Dumper\CompiledUrlMatcherDumper;

require __DIR__.'/vendor/autoload.php';
$dumper = new CompiledUrlMatcherDumper(require __DIR__.'/routes.php');
file_put_contents(__DIR__.'/compiled.php', $dumper->dump());
