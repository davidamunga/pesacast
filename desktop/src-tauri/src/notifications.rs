use tauri::AppHandle;

use crate::model::MpesaTransaction;

/// 1234567.5 as "1,234,567.50".
fn amount(value: f64) -> String {
    let text = format!("{value:.2}");
    let (whole, cents) = text.split_once('.').unwrap_or((&text, "00"));
    let mut out = String::new();
    for (i, c) in whole.chars().enumerate() {
        if i > 0 && (whole.len() - i) % 3 == 0 {
            out.push(',');
        }
        out.push(c);
    }
    format!("{out}.{cents}")
}

/// The title and text of a notification. Never the balance: customers may see the screen.
fn words(txn: &MpesaTransaction) -> (String, String) {
    let till = txn.account.as_deref() == Some("till");
    let happened = match txn.direction.as_str() {
        "received" if till => "received on till",
        "withdrawn" if till => "withdrawn from till",
        "paid" if till => "paid from till",
        "received" => "received",
        "sent" => "sent",
        "paid" => "paid",
        "withdrawn" => "withdrawn",
        "deposited" => "deposited",
        "reversed" => "reversed",
        "airtime" => "of airtime bought",
        "fuliza" => "of Fuliza repaid",
        "settlement_in" => "settled in",
        "settlement_out" => "settled to head office",
        _ => "moved",
    };
    (
        format!("{} {} {happened}", txn.currency, amount(txn.amount)),
        format!("{}, {}", txn.from, txn.reference),
    )
}

pub fn show_notification(app: &AppHandle, txn: &MpesaTransaction) {
    let (title, body) = words(txn);

    let identifier = app.config().identifier.clone();

    // tauri-plugin-notification hard-codes "com.apple.Terminal" as the macOS
    // application sender when tauri::is_dev() is true, forcing the Terminal icon
    // on every notification in dev builds.  Using notify-rust directly and always
    // passing the real bundle identifier fixes the icon in both dev and production.
    tauri::async_runtime::spawn(async move {
        #[cfg(target_os = "macos")]
        let _ = notify_rust::set_application(&identifier);

        let mut n = notify_rust::Notification::new();
        n.summary(&title).body(&body);

        // On non-macOS platforms the icon is an XDG icon name or app identifier.
        #[cfg(not(target_os = "macos"))]
        n.icon(&identifier);

        if let Err(e) = n.show() {
            eprintln!("Failed to show notification: {e}");
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    fn txn(direction: &str, account: Option<&str>) -> MpesaTransaction {
        let mut value = serde_json::json!({
            "type": "mpesa_txn", "direction": direction, "amount": 1200.0, "currency": "KES",
            "from": "GRACE ACHIENG", "ref": "TLT8K2M4QA", "time": "2026-12-29T14:30:00+03:00",
            "balance": 98765.0
        });
        if let Some(account) = account {
            value["account"] = account.into();
        }
        serde_json::from_value(value).unwrap()
    }

    #[test]
    fn says_what_came_in_without_the_balance() {
        let (title, body) = words(&txn("received", None));
        assert_eq!(title, "KES 1,200.00 received");
        assert_eq!(body, "GRACE ACHIENG, TLT8K2M4QA");
        assert_eq!(
            words(&txn("received", Some("till"))).0,
            "KES 1,200.00 received on till"
        );
    }

    #[test]
    fn groups_thousands() {
        assert_eq!(amount(5.0), "5.00");
        assert_eq!(amount(999.5), "999.50");
        assert_eq!(amount(1000.0), "1,000.00");
        assert_eq!(amount(1234567.5), "1,234,567.50");
    }
}
