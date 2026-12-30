use tauri::AppHandle;

use crate::model::MpesaTransaction;

pub fn show_notification(app: &AppHandle, txn: &MpesaTransaction) {
    let till = txn.account.as_deref() == Some("till");
    let title = match txn.direction.as_str() {
        "received" if till => format!("Till received {} {:.2}", txn.currency, txn.amount),
        "withdrawn" if till => format!("Withdrawn from till {} {:.2}", txn.currency, txn.amount),
        "paid" if till => format!("Paid from till {} {:.2}", txn.currency, txn.amount),
        "deposited" => format!("Cash deposited {} {:.2}", txn.currency, txn.amount),
        "reversed" => format!("Payment reversed {} {:.2}", txn.currency, txn.amount),
        "received" => format!("M-PESA received {} {:.2}", txn.currency, txn.amount),
        "sent" => format!("M-PESA sent {} {:.2}", txn.currency, txn.amount),
        "paid" => format!("M-PESA paid {} {:.2}", txn.currency, txn.amount),
        "withdrawn" => format!("M-PESA withdrawn {} {:.2}", txn.currency, txn.amount),
        "airtime" => format!("Airtime {} {:.2}", txn.currency, txn.amount),
        "fuliza" => format!("Fuliza repayment {} {:.2}", txn.currency, txn.amount),
        _ => format!("M-PESA transaction {} {:.2}", txn.currency, txn.amount),
    };

    let body = if let Some(cost) = txn.transaction_cost {
        format!(
            "{} • Ref: {} • Bal: {} {:.2} • Cost: {} {:.2}",
            txn.from, txn.reference, txn.currency, txn.balance, txn.currency, cost
        )
    } else {
        format!(
            "{} • Ref: {} • Bal: {} {:.2}",
            txn.from, txn.reference, txn.currency, txn.balance
        )
    };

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
