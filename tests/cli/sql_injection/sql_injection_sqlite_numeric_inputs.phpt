--TEST--
SQLite handles numeric lists and space-separated numbers without firewall blocking

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_BLOCK=1

--GET--
ids=1%2C%202%2C%203&phone=123%20456

--FILE--
<?php
$pdo = new PDO('sqlite::memory:');
$pdo->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION);
$ids = implode(', ', array_map('intval', explode(',', $_GET['ids'])));
$phone = $pdo->quote($_GET['phone']);

echo $pdo->query("SELECT 2 WHERE 2 IN ($ids)")->fetchColumn(), "\n";
echo $pdo->query("SELECT $phone")->fetchColumn(), "\n";

try {
    $pdo->query("SELECT 1 WHERE 1 = 123 456");
} catch (PDOException $e) {
    echo "SQLite rejected the invalid query\n";
}
?>

--EXPECT--
2
123 456
SQLite rejected the invalid query
