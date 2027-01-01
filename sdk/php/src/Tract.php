<?php

declare(strict_types=1);

namespace Tract;

/**
 * The client.
 *
 *     $tract = new Tract($key);
 *     $tract->transactions->create([...Money::of('150.00', 'BRL'),
 *         'source' => '@clientes', 'destination' => '@caixa', 'reference' => 'pedido-1', 'description' => 'Venda']);
 *
 * @phpstan-import-type Run from Types
 * @phpstan-import-type Finding from Types
 */
final class Tract extends Groups
{
    /** Where Tract runs for whoever does not run their own. */
    public const HOSTED = 'https://tractledger.onrender.com';

    /** Transactions that can be sent again without moving the money twice. */
    public readonly SafeTransactions $transactions;

    /**
     * @param string|null $apiKey created at "Chaves de API" in the app, or TRACT_API_KEY
     * @param string|null $url TRACT_URL, or the hosted app, when left out
     * @param int $maxRetries how many times a request is made again when the server could not take it
     * @param float $timeout how long one try may take, in seconds
     * @param bool $allowInsecure lets the key travel without HTTPS to a server that is not this computer
     */
    public function __construct(#[\SensitiveParameter] ?string $apiKey = null, ?string $url = null, int $maxRetries = 2, float $timeout = 60.0, bool $allowInsecure = false, ?Caller $caller = null)
    {
        $caller ??= new Caller($apiKey, $url, $maxRetries, $timeout, $allowInsecure);
        parent::__construct($caller);
        $this->transactions = new SafeTransactions($caller);
    }

    /**
     * Compares a bank statement with your sales, and says what does not match, the worst first.
     * The same files twice change nothing.
     *
     * @param string $account where the statement is from. It is created when there is none with this name
     * @param 'plain'|'br'|'us'|null $amountFormat plain for 1234.56, br for 1.234,56 and us for 1,234.56
     *
     * @return array{run: Run, findings: list<Finding>, balanced: bool}
     */
    public function check(Upload $statement, Upload $sales, string $account, ?string $amountFormat = null, string $currency = 'BRL', int $precision = 100): array
    {
        $id = null;
        foreach ($this->sources->listAll(['active' => 'true']) as $source) {
            if (($source['name'] ?? null) === $account && ($source['kind'] ?? null) === 'file') {
                $id = $source['source_id'] ?? null;
                break;
            }
        }
        if ($id === null) {
            $new = ['name' => $account, 'kind' => 'file', 'currency' => $currency, 'precision' => $precision, 'active' => true];
            if ($amountFormat !== null) {
                $new['config'] = ['amount_format' => $amountFormat];
            }
            $id = $this->sources->create($new)['source_id'] ?? '';
        }
        $ingest = $this->sources->upload($id, $statement);
        $form = ['currency' => $currency, 'precision' => $precision, 'label' => $sales->name];
        if ($amountFormat !== null) {
            $form['amount_format'] = $amountFormat;
        }
        $this->book->upload($sales, $form);
        $run = $this->sources->match($id, ($ingest['record_count'] ?? 0) > 0 && isset($ingest['ingest_id']) ? ['ingest_id' => $ingest['ingest_id']] : []);
        $findings = iterator_to_array($this->runs->findingsAll($run['run_id'] ?? '', ['status' => 'open']), false);
        $weight = ['high' => 0, 'medium' => 1, 'low' => 2];
        usort($findings, static fn (array $a, array $b): int => $weight[$a['severity'] ?? 'low'] <=> $weight[$b['severity'] ?? 'low']);

        return ['run' => $run, 'findings' => $findings, 'balanced' => $findings === []];
    }
}

/**
 * @phpstan-import-type RecordTransaction from Types
 * @phpstan-import-type Transaction from Types
 */
final class SafeTransactions extends Transactions
{
    /**
     * Records a transaction. The reference is yours and is taken once, so when the network fails on
     * the way this sends it again, and answers with the first one if that had arrived.
     *
     * @param RecordTransaction $body
     *
     * @return Transaction
     */
    public function create(array $body): array
    {
        $before = new class () {
            /** Nobody knows whether one of the tries before was done. */
            public bool $unsure = false;
        };
        $once = function () use ($body, $before): mixed {
            try {
                return $this->api->once('POST', '/transactions', body: $body);
            } catch (TractException $e) {
                if ($before->unsure && $e->errorCode === 'TXN_DUPLICATE_REFERENCE' && !($body['dry_run'] ?? false)) {
                    return $this->byReference($body['reference']);
                }
                $before->unsure = $before->unsure || $e->unsure();

                throw $e;
            }
        };

        return $this->api->repeat(true, $once);
    }
}
