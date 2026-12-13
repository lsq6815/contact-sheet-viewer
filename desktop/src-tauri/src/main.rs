#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod sidecar;

use tauri::{Manager, RunEvent, WebviewUrl, WebviewWindowBuilder};

fn main() {
    if std::env::args().any(|arg| arg == "--selftest") {
        match sidecar::selftest() {
            Ok(report) => println!("{report}"),
            Err(error) => {
                eprintln!("selftest failed: {error}");
                std::process::exit(1);
            }
        }
        return;
    }

    let app = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.show();
                let _ = window.unminimize();
                let _ = window.set_focus();
            }
        }))
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let sidecar = sidecar::Sidecar::start().map_err(|error| error.to_string())?;
            let url = url::Url::parse(&format!("http://127.0.0.1:{}/", sidecar.port()))
                .map_err(|error| error.to_string())?;

            WebviewWindowBuilder::new(app, "main", WebviewUrl::External(url))
                .title("Contact Sheet Viewer")
                .inner_size(1440.0, 900.0)
                .min_inner_size(960.0, 640.0)
                .disable_drag_drop_handler()
                .build()?;

            app.manage(sidecar);
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("failed to build the desktop shell");

    app.run(|app_handle, event| {
        if matches!(event, RunEvent::Exit) {
            if let Some(sidecar) = app_handle.try_state::<sidecar::Sidecar>() {
                sidecar.stop();
            }
        }
    });
}
