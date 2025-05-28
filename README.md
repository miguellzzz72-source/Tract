![Tract logo](https://res.cloudinary.com/dmxizylxw/image/upload/v1719884842/tract-github-logo_twgk1x.png)

## Status at a Glance
![Build and Test Status](https://github.com/miguellzzz72-source/tract/actions/workflows/go.yml/badge.svg)
![Deploy to Docker Status](https://github.com/miguellzzz72-source/tract/actions/workflows/docker-publish.yml/badge.svg)
![Linter Status](https://github.com/miguellzzz72-source/tract/actions/workflows/lint.yml/badge.svg)
[![Contributor Covenant](https://img.shields.io/badge/Contributor%20Covenant-2.1-4baaaa.svg)](code_of_conduct.md)

## Open-source fintech ledger for the internet

Tract Ledger is an open-source fintech database for building fintech products to standard and at scale. We designed Tract to help developers do three things well:

1. Accurately record transactions in their system.
2. Correctly manage complex flow of funds and transaction data.
3. Reliably manage the size of your transactions as your product scales.

## About Tract

Building fintech starts off simple, and gets quickly difficult & complex the more time you spend with it. Tract offers specialized tools to help developers today manage and navigate this complexity correctly for their respective organizations.

Every fintech product is made up of transactions — happening concurrently, moving all the time from one place to another. Sometimes, they will interact with parties outside of your application like cards, deposits, bank accounts, etc; sometimes, they happen within your application between user balances or to/fro your organization accounts.

With Tract, you get a full-service starting point for building, managing and operating money movement and store of value in a reliable, secure and scaleable way. Here are some use-cases of the Tract Ledger:

- [Multi-currency wallets](https://docs.miguellzzz72-source.com/ledger/examples/multicurrency-wallets)
- [Virtual card issuance](https://docs.miguellzzz72-source.com/ledger/examples/virtual-cards-issuance)
- [Loyalty points system](https://docs.miguellzzz72-source.com/ledger/examples/customer-loyalty-points-system)
- [Expense management system](https://docs.miguellzzz72-source.com/ledger/examples/expense-management)
- [Escrow application](https://docs.miguellzzz72-source.com/ledger/examples/escrow-application)
- [Savings application](https://docs.miguellzzz72-source.com/ledger/examples/savings-application)

## Quick Links
- [Visit the Tract Website](https://miguellzzz72-source.com)
- [Our developer documentation](https://docs.miguellzzz72-source.com)

## Quickstart

The fastest way to get acquainted with Tract is by [installing Tract](#installation). If you'd like to read more information about how Tract works, you can get started here:

- [Welcome to Tract](https://docs.miguellzzz72-source.com/intro/welcome)
- [Understanding Double Entry](https://docs.miguellzzz72-source.com/ledger/guide/double-entry-101)
- [Create ledgers and ledger balances](https://docs.miguellzzz72-source.com/ledger/tutorial/create-a-ledger)
- [Record a transaction](https://docs.miguellzzz72-source.com/ledger/tutorial/record-a-transaction)

## Installation

To install Tract, make sure you have [Docker](https://www.docker.com/) and [Compose](https://docs.docker.com/compose/) installed and running on your machine.

To get started with Tract, first clone the repository into your machine:
```
git clone https://github.com/tractledger/Tract && cd Tract
```
and create a configuration file, `tract.json`:
```
touch tract.json
```
then copy and save the following configuration:
```json
{
  "project_name": "Tract",
  "data_source": {
    "dns": "postgres://postgres:password@postgres:5432/tract?sslmode=disable"
  },
  "redis": {
    "dns": "redis:6379"
  },
  "server": {
    "domain": "tract.io",
    "ssl": false,
    "ssl_email": "miguellzzz72-source@gmail.com",
    "port": "5001"
  },
  "notification": {
    "slack": {
      "webhook_url": "https://hooks.slack.com"
    }
  }
}
```
then start your Tract server with Docker Compose:
```
docker compose up
```

## Contributions

Contributions and feedback are welcome and encouraged. Join our [Discord community](https://discord.gg/7WNv94zPpx) to do so, and connect with other developers from around the world.

## License

This project uses the [Apache License 2.0](LICENSE.md).
