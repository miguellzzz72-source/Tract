<?php

// The tests, without a test library: it ends badly when one fails.

declare(strict_types=1);

use Tract\Caller;
use Tract\Money;
use Tract\Tract;
use Tract\TractException;
use Tract\Upload;
use Tract\Webhooks;

require __DIR__ . '/../vendor/autoload.php';

$failed = 0;

function test(string $name, Closure $test): void
{
    global $failed;
    try {
        $test();
        echo "ok   {$name}\n";
    } catch (Throwable $e) {
        ++$failed;
        echo "FAIL {$name}\n{$e}\n";
    }
}

function same(mixed $got, mixed $want): void
{
    if ($got !== $want) {
        throw new LogicException('got ' . var_export($got, true) . ', want ' . var_export($want, true));
    }
}

/**
 * @template E of Throwable
 *
 * @param class-string<E> $kind
 *
 * @return E
 */
function refused(string $kind, Closure $test): Throwable
{
    try {
        $test();
    } catch (Throwable $e) {
        if ($e instanceof $kind) {
            return $e;
        }

        throw $e;
    }

    throw new LogicException('it was accepted');
}

/** Answers each request with the next of the answers, and keeps what was asked. */
final class Fake
{
    /** @var list<array{string, list<string>, ?string}> */
    public array $asked = [];

    public readonly Tract $tract;

    /** @param list<array{int, string}|null> $left null drops the connection */
    public function __construct(private array $left)
    {
        $this->tract = new Tract(caller: new Caller('segredo', 'http://localhost:1/', send: function (string $method, string $url, array $headers, ?string $data): array {
            $this->asked[] = [$method . ' ' . substr($url, strlen('http://localhost:1')), $headers, $data];
            $answer = count($this->left) > 1 ? array_shift($this->left) : $this->left[0];

            return $answer === null ? throw new TractException(0, 'NETWORK', 'dropped') : [$answer[0], [], $answer[1]];
        }, sleep: static function (float $seconds): void {
        }));
    }

    /** @return list<string> */
    public function whats(): array
    {
        return array_column($this->asked, 0);
    }
}

$taken = [409, '{"error":"no","error_detail":{"code":"TXN_DUPLICATE_REFERENCE","message":"no"}}'];
$sale = [...Money::of('150.00', 'BRL'), 'source' => '@a', 'destination' => '@b', 'reference' => 'r1', 'description' => 'x'];

test('a transaction whose answer was lost is not made twice', function () use ($taken, $sale): void {
    $fake = new Fake([null, $taken, [200, '{"transaction_id":"txn_1"}']]);
    same($fake->tract->transactions->create($sale)['transaction_id'] ?? null, 'txn_1');
    same($fake->whats(), ['POST /transactions', 'POST /transactions', 'GET /transactions/reference/r1']);
    same($fake->asked[0][1][0], 'X-Tract-Key: segredo');
});

test('a reference used before is an error', function () use ($taken, $sale): void {
    $fake = new Fake([$taken]);
    $e = refused(TractException::class, fn () => $fake->tract->transactions->create($sale));
    same([$e->errorCode, $e->status, count($fake->asked)], ['TXN_DUPLICATE_REFERENCE', 409, 1]);
});

test('only what is safe is tried again', function (): void {
    $fake = new Fake([null]);
    same(refused(TractException::class, fn () => $fake->tract->transactions->refund('txn_1'))->errorCode, 'NETWORK');
    same(count($fake->asked), 1);
    same($fake->asked[0][2], '{}');
    same((new Fake([[503, 'down'], [201, '{"transaction_id":"txn_2"}']]))->tract->transactions->refund('txn_1')['transaction_id'] ?? null, 'txn_2');
    same((new Fake([[502, '<html>'], [200, '{"ledger_id":"ldg_1"}']]))->tract->ledgers->get('ldg_1')['ledger_id'] ?? null, 'ldg_1');
});

test('lists go on until a page comes short', function (): void {
    $fake = new Fake([[200, '[{"transaction_id":"1"},{"transaction_id":"2"}]'], [200, '[{"transaction_id":"3"}]']]);
    $ids = [];
    foreach ($fake->tract->transactions->listAll(['limit' => 2, 'status_eq' => 'APPLIED']) as $t) {
        $ids[] = $t['transaction_id'] ?? null;
    }
    same($ids, ['1', '2', '3']);
    same($fake->whats()[1], 'GET /transactions?limit=2&offset=2&status_eq=APPLIED');
    same((new Fake([[200, 'null']]))->tract->ledgers->list(), []);
});

test('money keeps every digit', function () use ($sale): void {
    same(Money::of('1234.5', 'BRL'), ['precise_amount' => 123450, 'precision' => 100, 'currency' => 'BRL']);
    same(Money::of('10.0', 'JPY')['precise_amount'], 10);
    same(Money::of('0.05', 'BRL')['precise_amount'], 5);
    same(Money::of('0', 'BRL')['precise_amount'], 0);
    same([Money::plain(-5, 100), Money::plain('90071992547409931230000', 100), Money::plain(7, 1)], ['-0.05', '900719925474099312300.00', '7']);
    foreach (['1,50', '-1', '1.', '', 'abc', '1e3', '1.234', "1\n"] as $bad) {
        refused(InvalidArgumentException::class, fn () => Money::of($bad, 'BRL'));
    }
    refused(OverflowException::class, fn () => Money::of('900719925474099312300.00', 'BRL'));
    $fake = new Fake([[201, '{"precise_amount":90071992547409931230000}']]);
    same($fake->tract->transactions->create($sale)['precise_amount'] ?? null, '90071992547409931230000');
});

test('files go as a form', function (): void {
    $fake = new Fake([[201, '{"imported":1}']]);
    same($fake->tract->book->upload(new Upload("ven\"das\r\n.csv", 'data;valor'), ['currency' => 'BRL', 'precision' => 100])['imported'] ?? null, 1);
    foreach (["name=\"currency\"\r\n\r\nBRL", 'filename="ven_das__.csv"', 'data;valor'] as $part) {
        same(str_contains((string) $fake->asked[0][2], $part), true);
    }
});

test('the key only travels safely, and only to Tract', function (): void {
    refused(InvalidArgumentException::class, fn () => new Tract('k', 'http://example.com'));
    refused(InvalidArgumentException::class, fn () => new Tract('k', 'ftp://localhost'));
    $fake = new Fake([[302, '']]);
    same(refused(TractException::class, fn () => $fake->tract->ledgers->list())->errorCode, 'HTTP_302');
    $fake = new Fake([[200, '{}']]);
    $fake->tract->ledgers->get('../api-keys?x=1');
    same($fake->whats()[0], 'GET /ledgers/..%2Fapi-keys%3Fx%3D1');
    refused(InvalidArgumentException::class, fn () => $fake->tract->ledgers->get(''));
    refused(InvalidArgumentException::class, fn () => $fake->tract->ledgers->get('..'));
    ob_start();
    var_dump($fake->tract);
    same(str_contains((string) ob_get_clean(), 'segredo'), false);
});

test('a notice is believed only when it is signed and recent', function (): void {
    $sign = fn (string $payload, string $at): string => hash_hmac('sha256', "{$at}.{$payload}", 'chave');
    $now = (string) time();
    $old = (string) (time() - 600);
    same(Webhooks::verify('{"a":1}', $sign('{"a":1}', $now), $now, 'chave'), true);
    same(Webhooks::verify('{"a":2}', $sign('{"a":1}', $now), $now, 'chave'), false);
    same(Webhooks::verify('{"a":1}', $sign('{"a":1}', $now), $now, 'outra'), false);
    same(Webhooks::verify('{"a":1}', $sign('{"a":1}', $old), $old, 'chave'), false);
    same(Webhooks::verify('{"a":1}', null, $now, 'chave'), false);
    refused(InvalidArgumentException::class, fn () => Webhooks::verify('', '', $now, ''));
});

test('an event is believed only when it is signed and recent', function (): void {
    // The example of standardwebhooks.com, which is old on purpose.
    [$body, $id, $at] = ['{"test": 2432232314}', 'msg_p5jXN8AQM9LWM0D4loKWxJek', '1614265330'];
    [$good, $secret, $ever] = ['v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=', 'whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw', PHP_INT_MAX];
    same(Webhooks::verifyEvent($body, $id, $at, $good, $secret, $ever), true);
    same(Webhooks::verifyEvent($body, $id, $at, 'v1,AAAA ' . $good, $secret, $ever), true);
    same(Webhooks::verifyEvent($body, $id, $at, $good, $secret), false);
    same(Webhooks::verifyEvent('{}', $id, $at, $good, $secret, $ever), false);
    same(Webhooks::verifyEvent($body, 'msg_x', $at, $good, $secret, $ever), false);
    same(Webhooks::verifyEvent($body, $id, $at, null, $secret, $ever), false);
    same(Webhooks::verifyEvent($body, $id, $at, $good, 'whsec_AAAA', $ever), false);
    refused(InvalidArgumentException::class, fn () => Webhooks::verifyEvent($body, $id, $at, $good, 'chave', $ever));
});

if (getenv('TRACT_URL') === false) {
    echo "skip a real server: TRACT_URL is not set\n";
} else {
    test('a real server', function (): void {
        $tract = new Tract();
        $run = 'php-' . (int) (microtime(true) * 1000);
        $box = "@{$run}-caixa";
        $move = fn (string $reference, string $value, bool $inflight = false): array => [
            ...Money::of($value, 'BRL'), 'source' => "@{$run}-clientes", 'destination' => $box, 'reference' => "{$run}-{$reference}",
            'description' => 'Venda', 'skip_queue' => true, 'allow_overdraft' => true, 'inflight' => $inflight,
        ];
        $holds = fn (int $want) => same($tract->balances->byName($box, 'BRL')['balance'] ?? null, $want);

        $made = $tract->transactions->create($move('a', '150.00'));
        same([$made['status'] ?? null, $made['precise_amount'] ?? null], ['APPLIED', 15000]);
        same(refused(TractException::class, fn () => $tract->transactions->create($move('a', '150.00')))->errorCode, 'TXN_DUPLICATE_REFERENCE');
        same($tract->transactions->byReference("{$run}-a")['transaction_id'] ?? null, $made['transaction_id']);
        $holds(15000);
        $tract->transactions->refund($made['transaction_id'], ['skip_queue' => true]);
        $holds(0);

        $held = $tract->transactions->create($move('b', '20.00', true));
        same($held['status'] ?? null, 'INFLIGHT');
        $tract->transactions->settle($held['transaction_id'], ['status' => 'commit', 'skip_queue' => true]);
        $holds(2000);

        $want = array_map(fn (int $n) => $tract->transactions->create($move("c{$n}", '1.00'))['reference'] ?? null, [1, 2, 3]);
        $found = array_column(iterator_to_array($tract->transactions->listAll(['limit' => 2, 'reference_like' => "{$run}-c%"]), false), 'reference');
        sort($found);
        same($found, $want);

        $sales = "date;amount;reference;description\n2026-02-01;100.00;{$run}-1;Venda 1\n2026-02-02;50.00;{$run}-2;Venda 2\n";
        foreach ([1, 2] as $_) { // The same files change nothing.
            $check = $tract->check(new Upload('extrato.csv', "{$sales}2026-02-03;-3.50;{$run}-t;Tarifa\n"), new Upload('vendas.csv', $sales), $run, 'plain');
            same($check['balanced'], false);
            same(array_map(fn (array $f) => ($f['kind'] ?? '') . ' ' . ($f['amount'] ?? ''), $check['findings']), ['missing_in_ledger -3.50']);
        }
    });
}
exit($failed === 0 ? 0 : 1);
