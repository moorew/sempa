mod commands;
mod db;
mod sync;
mod tray;
mod windows;

use tauri::Manager;
use std::io::Write;

/// Write a line to a startup log file in a location that's always writable,
/// so a launch failure is never silent (Windows release builds have no console).
/// Writes to the OS temp dir, which exists and is writable on every platform.
pub(crate) fn startup_log(msg: &str) {
    let path = std::env::temp_dir().join("sempa-startup.log");
    if let Ok(mut f) = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(&path)
    {
        let _ = writeln!(f, "[sempa] {msg}");
    }
    // Also emit to stderr for dev/console builds.
    eprintln!("[sempa] {msg}");
}

/// Sempa Dock appliance mode: the Pi kiosk passes `--dock` or sets SEMPA_DOCK=1.
fn dock_mode() -> bool {
    std::env::args().any(|a| a == "--dock") || std::env::var("SEMPA_DOCK").is_ok()
}

/// Size a window to most of its monitor's work area (never below the config's
/// 1280x820 unless the screen is smaller) and centre it. On Wayland the
/// compositor picks the position, so the centring only applies on X11.
#[cfg(target_os = "linux")]
fn fit_to_screen<R: tauri::Runtime>(win: &tauri::WebviewWindow<R>) -> tauri::Result<()> {
    let monitor = match win.current_monitor()? {
        Some(m) => Some(m),
        None => match win.primary_monitor()? {
            Some(m) => Some(m),
            None => win.available_monitors()?.into_iter().next(),
        },
    };
    let Some(monitor) = monitor else {
        return Ok(());
    };
    let scale = monitor.scale_factor();
    let work = monitor.work_area();
    let origin = work.position.to_logical::<f64>(scale);
    let area = work.size.to_logical::<f64>(scale);
    let width = (area.width * 0.85).max(1280.0).min(area.width);
    let height = (area.height * 0.85).max(820.0).min(area.height);
    win.set_size(tauri::LogicalSize::new(width, height))?;
    // Not center(): it reads the window's current (config) size, which the
    // resize above hasn't applied yet, and the oversized window lands in a corner.
    win.set_position(tauri::LogicalPosition::new(
        origin.x + (area.width - width) / 2.0,
        origin.y + (area.height - height) / 2.0,
    ))
}

/// Undo what deep-link `register_all()` did on a deb/rpm install in versions before 1.34.2:
/// it wrote `~/.local/share/applications/<binary>-handler.desktop` and made it
/// the default `x-scheme-handler/sempa`, shadowing the packaged entry. Only a
/// handler that points at this binary is removed, so an AppImage's is left alone.
#[cfg(target_os = "linux")]
fn remove_stale_scheme_handler<R: tauri::Runtime>(
    app: &tauri::AppHandle<R>,
) -> Result<(), Box<dyn std::error::Error>> {
    use tauri_plugin_deep_link::DeepLinkExt;

    let exe = tauri::utils::platform::current_exe()?;
    let Some(bin) = exe.file_name() else {
        return Ok(());
    };
    let applications = app.path().data_dir()?.join("applications");
    let handler = applications.join(format!("{}-handler.desktop", bin.to_string_lossy()));
    let Ok(contents) = std::fs::read_to_string(&handler) else {
        return Ok(()); // nothing registered: the usual case
    };
    if !contents.contains(&format!("Exec=\"{}\" %u", exe.display())) {
        return Ok(());
    }
    // unregister() clears the mimeapps.list default (only if it names this
    // handler) and the handler's MimeType, and refreshes the desktop database.
    app.deep_link().unregister("sempa")?;
    std::fs::remove_file(&handler)?;
    let _ = std::process::Command::new("update-desktop-database")
        .arg(&applications)
        .status();
    startup_log("setup: removed the stale sempa-handler.desktop scheme handler");
    Ok(())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    // Install a panic hook before anything else so any startup panic (e.g. a
    // bad plugin config, a missing WebView2 runtime) is recorded to disk rather
    // than vanishing silently on a windowed Windows build.
    std::panic::set_hook(Box::new(|info| {
        startup_log(&format!("PANIC: {info}"));
    }));

    startup_log("starting up");

    let context = tauri::generate_context!();

    // Linux: name the app after its identifier (`ca.sempa.Sempa`) before GTK
    // starts. GTK 3 sends the GLib program name as the Wayland xdg_toplevel
    // app_id and the X11 WM_CLASS instance; left alone it's the binary name
    // (`sempa`), which matches neither the .desktop entry's StartupWMClass nor
    // the Flatpak id, so GNOME shows a generic icon and a second dock entry.
    // Tauri's `enableGTKAppId` doesn't help here: it sets the GApplication id
    // (and claims that D-Bus name), but GTK 3 still takes the app_id from the
    // program name. This must run before tauri::Builder, which initialises GTK.
    #[cfg(target_os = "linux")]
    gtk::glib::set_prgname(Some(context.config().identifier.as_str()));

    let mut builder = tauri::Builder::default();

    // Single-instance MUST be the first plugin registered: it acquires the lock
    // before anything else, so a second launch is intercepted and its argv (incl.
    // any sempa:// deep link) is forwarded to the running instance. Desktop-only —
    // there is no mobile target for this Tauri build (Android ships via Capacitor).
    // The plugin's `deep-link` feature wires forwarded URLs into the deep-link
    // plugin's on-open-url event automatically; this callback just surfaces the
    // existing window so a re-launch (or a .desktop action) focuses Sempa.
    #[cfg(desktop)]
    {
        builder = builder.plugin(tauri_plugin_single_instance::init(|app, _argv, _cwd| {
            if let Some(win) = app.get_webview_window("main") {
                let _ = win.show();
                let _ = win.unminimize();
                let _ = win.set_focus();
            }
        }));
    }

    // Global quick-add shortcut (desktop). The handler opens the centered
    // Quick-Add window on key-down; the shortcut itself is registered in setup.
    #[cfg(desktop)]
    {
        use tauri_plugin_global_shortcut::ShortcutState;
        builder = builder.plugin(
            tauri_plugin_global_shortcut::Builder::new()
                .with_handler(|app, _shortcut, event| {
                    if matches!(event.state(), ShortcutState::Pressed) {
                        if let Err(e) = crate::windows::create_quick_add(app) {
                            startup_log(&format!("global quick-add failed: {e}"));
                        }
                    }
                })
                .build(),
        );
    }

    // Linux: GTK capitalises the program name into the X11 WM_CLASS class
    // (`Ca.sempa.Sempa`) when it initialises. Put the exact id back before any
    // window exists; plugin setup runs after GTK init and before the config
    // windows are created.
    #[cfg(target_os = "linux")]
    {
        builder = builder.plugin(
            tauri::plugin::Builder::<tauri::Wry>::new("linux-wm-class")
                .setup(|app, _api| {
                    gtk::gdk::set_program_class(&app.config().identifier);
                    Ok(())
                })
                .build(),
        );
    }

    // Linux: remember the main window's size, position and maximised state
    // between launches (the first launch is sized to the screen in setup).
    // Not in Dock mode, which is always fullscreen, and never the visibility:
    // an autostart `--minimized` launch must stay hidden.
    #[cfg(target_os = "linux")]
    if !dock_mode() {
        use tauri_plugin_window_state::StateFlags;
        builder = builder.plugin(
            tauri_plugin_window_state::Builder::new()
                .with_state_flags(StateFlags::SIZE | StateFlags::POSITION | StateFlags::MAXIMIZED)
                .with_filter(|label| label == "main")
                .build(),
        );
    }

    let result = builder
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(
            tauri_plugin_sql::Builder::new()
                .add_migrations("sqlite:sempa.db", db::get_migrations())
                .build(),
        )
        .plugin(tauri_plugin_autostart::init(
            tauri_plugin_autostart::MacosLauncher::LaunchAgent,
            Some(vec!["--minimized"]),
        ))
        .plugin(tauri_plugin_store::Builder::new().build())
        .setup(|app| {
            startup_log("setup: begin");

            // Register the sempa:// scheme with the running binary at runtime.
            // Best-effort: a sandboxed/locked-down environment may refuse, which
            // must not block startup.
            //
            // Linux: only the AppImage needs this. deb/rpm/Flatpak install a
            // .desktop entry whose MimeType already declares the scheme, and
            // registering anyway writes a second, icon-less `sempa-handler.desktop`
            // and makes it the default handler over the packaged entry. On those,
            // remove the handler an earlier version registered instead.
            #[cfg(desktop)]
            {
                use tauri_plugin_deep_link::DeepLinkExt;
                #[cfg(target_os = "linux")]
                let result = if app.env().appimage.is_some() {
                    app.deep_link().register_all().map_err(|e| e.to_string())
                } else {
                    remove_stale_scheme_handler(app.handle()).map_err(|e| e.to_string())
                };
                #[cfg(not(target_os = "linux"))]
                let result = app.deep_link().register_all().map_err(|e| e.to_string());
                if let Err(e) = result {
                    startup_log(&format!("setup: deep-link registration failed (non-fatal): {e}"));
                }
            }

            // Linux: first launch (no saved window state yet) opens the main
            // window at a size that suits the screen instead of the fixed
            // 1280x820 from the config, which is tiny on a large monitor.
            #[cfg(target_os = "linux")]
            if !dock_mode() {
                use tauri_plugin_window_state::AppHandleExt;
                let saved = app
                    .path()
                    .app_config_dir()
                    .map(|dir| dir.join(app.handle().filename()).exists())
                    .unwrap_or(true);
                if !saved {
                    if let Some(win) = app.get_webview_window("main") {
                        if let Err(e) = fit_to_screen(&win) {
                            startup_log(&format!("setup: sizing the main window failed (non-fatal): {e}"));
                        }
                    }
                }
            }

            // Register the global quick-add shortcut. Best-effort: under Wayland
            // this needs the GlobalShortcuts portal (compositor-dependent), so a
            // failure here must not block startup — the tray + window still work.
            #[cfg(desktop)]
            {
                use tauri_plugin_global_shortcut::GlobalShortcutExt;
                if let Err(e) = app.global_shortcut().register("CommandOrControl+Shift+Space") {
                    startup_log(&format!(
                        "setup: global quick-add shortcut not registered (non-fatal): {e}"
                    ));
                }
            }

            // Initialize the system tray. A tray failure must not take the
            // whole app down — log it and continue so the window still opens.
            if let Err(e) = tray::create_tray(app.handle()) {
                startup_log(&format!("setup: tray creation failed (non-fatal): {e}"));
            }

            // Run database migrations on startup
            let app_handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                if let Err(e) = db::run_migrations(&app_handle).await {
                    eprintln!("Migration error: {e}");
                }
            });

            // Start the background sync engine
            let app_handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                sync::start_sync_loop(app_handle).await;
            });

            // DevTools open automatically in debug builds; release builds ship
            // without them. (A temporary release auto-open was used to diagnose
            // the sync issue — removed now that it's fixed.)
            #[cfg(debug_assertions)]
            if let Some(win) = app.get_webview_window("main") {
                win.open_devtools();
            }

            // Check if launched with --minimized flag (startup boot)
            let minimized = std::env::args().any(|a| a == "--minimized");
            if minimized {
                if let Some(win) = app.get_webview_window("main") {
                    let _ = win.hide();
                }
            }

            // Sempa Dock appliance mode (`--dock` arg or SEMPA_DOCK=1): the Pi
            // kiosk launches the same binary fullscreen and lands on /dock. The
            // cursor is hidden by the /dock CSS; on the appliance the device is
            // already paired (token present) so the auth gate doesn't redirect.
            if dock_mode() {
                if let Some(win) = app.get_webview_window("main") {
                    let _ = win.set_fullscreen(true);
                    let _ = win.set_decorations(false);
                    let _ = win.eval("window.location.replace('/dock')");
                }
            }

            startup_log("setup: complete");
            Ok(())
        })
        .on_window_event(|window, event| {
            if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                if window.label() == "main" {
                    // Windows/macOS: minimize to tray instead of closing — the tray
                    // (and native toast) keep background reminders alive. Linux:
                    // actually quit. GNOME/KDE often don't surface a
                    // StatusNotifierItem tray, so hiding would strand the app with
                    // no way to resurface it (and single-instance would just
                    // re-focus the hidden window on the next launch). Letting the
                    // close proceed exits the app.
                    #[cfg(not(target_os = "linux"))]
                    {
                        api.prevent_close();
                        let _ = window.hide();
                    }
                    #[cfg(target_os = "linux")]
                    let _ = api; // close proceeds → app exits
                }
            }
        })
        .invoke_handler(tauri::generate_handler![
            commands::get_today_task_count,
            commands::quick_add_task,
            commands::trigger_sync,
            commands::get_sync_status,
            commands::get_server_url,
            commands::set_server_url,
            commands::create_widget_window,
            commands::create_pomodoro_widget_window,
            commands::close_pomodoro_widget,
            commands::open_external,
            commands::show_reminder_popup,
            commands::close_reminder_popup,
            commands::create_sticky_note,
            commands::close_sticky_note,
            commands::save_sticky_positions,
            commands::get_sticky_positions,
            commands::update_taskbar_badge,
            commands::window_decoration_layout,
            commands::open_quick_add,
            commands::secret_get,
            commands::secret_set,
            commands::secret_delete,
            commands::install_target,
        ])
        .run(context);

    if let Err(e) = result {
        startup_log(&format!("FATAL: tauri runtime exited with error: {e}"));
        std::process::exit(1);
    }
}
