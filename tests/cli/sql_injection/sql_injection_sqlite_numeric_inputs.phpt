--TEST--
SQLite allows a list of IDs and a quoted phone number with spaces

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_BLOCK=1

--GET--
ids=1%2C%202%2C%203&phone=123%20456

--FILE--
<?php
$pdo = new PDO('sqlite::memory:');
$ids = implode(', ', array_map('intval', explode(',', $_GET['ids'])));
$phone = $pdo->quote($_GET['phone']);

echo $pdo->query("SELECT 2 WHERE 2 IN ($ids)")->fetchColumn(), "\n";
echo $pdo->query("SELECT $phone")->fetchColumn(), "\n";
?>

--EXPECT--
2
123 456
