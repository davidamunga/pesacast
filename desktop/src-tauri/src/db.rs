use rusqlite::{params, Connection, Result as SqlResult};
use tauri::command;

use crate::model::MpesaTransaction;

fn open(path: &str) -> SqlResult<Connection> {
    let conn = Connection::open(path)?;
    conn.execute_batch("PRAGMA journal_mode=WAL;")?;
    Ok(conn)
}

pub fn init_db(path: &str) -> SqlResult<()> {
    let mut conn = open(path)?;
    conn.execute_batch(&create("transactions"))?;
    add_account(&mut conn)
}

/// Two messages about a till can have the same code and time, so the direction is part of the key.
fn create(table: &str) -> String {
    format!(
        "CREATE TABLE IF NOT EXISTS {table} (
            ref         TEXT NOT NULL,
            time        TEXT NOT NULL,
            txn_type    TEXT NOT NULL,
            direction   TEXT NOT NULL,
            amount      REAL NOT NULL,
            currency    TEXT NOT NULL,
            party       TEXT NOT NULL,
            balance     REAL NOT NULL,
            txn_cost    REAL,
            account     TEXT,
            PRIMARY KEY (ref, time, direction)
        );"
    )
}

/// Databases from before 0.13 have a key without the direction, which SQLite can only change by
/// copying the table. It happens in one transaction: all of it, or nothing.
fn add_account(conn: &mut Connection) -> SqlResult<()> {
    let tx = conn.transaction()?;
    let done: bool = tx.query_row(
        "SELECT EXISTS (SELECT 1 FROM pragma_table_info('transactions') WHERE name = 'account')",
        [],
        |row| row.get(0),
    )?;
    if !done {
        tx.execute_batch(&create("transactions_new"))?;
        tx.execute_batch(
            "INSERT INTO transactions_new
                (ref, time, txn_type, direction, amount, currency, party, balance, txn_cost)
                SELECT ref, time, txn_type, direction, amount, currency, party, balance, txn_cost
                FROM transactions;
             DROP TABLE transactions;
             ALTER TABLE transactions_new RENAME TO transactions;",
        )?;
    }
    tx.commit()
}

pub fn save_transaction(path: &str, txn: &MpesaTransaction) -> SqlResult<()> {
    let conn = open(path)?;
    conn.execute(
        "INSERT OR IGNORE INTO transactions
            (ref, time, txn_type, direction, amount, currency, party, balance, txn_cost, account)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)",
        params![
            txn.reference,
            txn.time,
            txn.txn_type,
            txn.direction,
            txn.amount,
            txn.currency,
            txn.from,
            txn.balance,
            txn.transaction_cost,
            txn.account,
        ],
    )?;
    Ok(())
}

pub fn load_transactions(path: &str) -> SqlResult<Vec<MpesaTransaction>> {
    let conn = open(path)?;
    let mut stmt = conn.prepare(
        "SELECT ref, time, txn_type, direction, amount, currency, party, balance, txn_cost, account
         FROM transactions
         ORDER BY time DESC
         LIMIT 100",
    )?;
    let rows = stmt.query_map([], |row| {
        Ok(MpesaTransaction {
            reference: row.get(0)?,
            time: row.get(1)?,
            txn_type: row.get(2)?,
            direction: row.get(3)?,
            amount: row.get(4)?,
            currency: row.get(5)?,
            from: row.get(6)?,
            balance: row.get(7)?,
            transaction_cost: row.get(8)?,
            account: row.get(9)?,
        })
    })?;
    rows.collect()
}

// ── Tauri commands ──────────────────────────────────────────────────────────

#[command]
pub fn db_init(path: String) -> Result<(), String> {
    init_db(&path).map_err(|e| e.to_string())
}

#[command]
pub fn db_save_transaction(path: String, txn: MpesaTransaction) -> Result<(), String> {
    save_transaction(&path, &txn).map_err(|e| e.to_string())
}

#[command]
pub fn db_load_transactions(path: String) -> Result<Vec<MpesaTransaction>, String> {
    load_transactions(&path).map_err(|e| e.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn txn(direction: &str, account: Option<&str>) -> MpesaTransaction {
        MpesaTransaction {
            txn_type: "mpesa_txn".into(),
            direction: direction.into(),
            amount: 500.0,
            currency: "KES".into(),
            from: "X".into(),
            reference: "ABC".into(),
            time: "t1".into(),
            balance: 1.0,
            transaction_cost: None,
            account: account.map(Into::into),
        }
    }

    #[test]
    fn an_older_database_keeps_its_rows_and_takes_both_messages_of_a_settlement() {
        let path = std::env::temp_dir().join(format!("pesacast-test-{}.db", std::process::id()));
        let _ = std::fs::remove_file(&path);
        let path_text = path.to_str().unwrap();
        open(path_text)
            .unwrap()
            .execute_batch(
                "CREATE TABLE transactions (ref TEXT NOT NULL, time TEXT NOT NULL, txn_type TEXT NOT NULL,
                    direction TEXT NOT NULL, amount REAL NOT NULL, currency TEXT NOT NULL, party TEXT NOT NULL,
                    balance REAL NOT NULL, txn_cost REAL, PRIMARY KEY (ref, time));
                 INSERT INTO transactions VALUES ('OLD', 't0', 'mpesa_txn', 'received', 5, 'KES', 'Y', 9, NULL);",
            )
            .unwrap();
        init_db(path_text).unwrap();
        init_db(path_text).unwrap(); // every start does this
        for t in [
            txn("settlement_in", Some("till")),
            txn("settlement_out", Some("till")),
            txn("settlement_out", Some("till")),
        ] {
            save_transaction(path_text, &t).unwrap();
        }
        let all = load_transactions(path_text).unwrap();
        assert_eq!(all.len(), 3);
        assert_eq!(all[0].account.as_deref(), Some("till"));
        let old = all.iter().find(|t| t.reference == "OLD").unwrap();
        assert_eq!((old.amount, &old.account), (5.0, &None));
        for end in ["", "-wal", "-shm"] {
            let _ = std::fs::remove_file(format!("{path_text}{end}"));
        }
    }
}
