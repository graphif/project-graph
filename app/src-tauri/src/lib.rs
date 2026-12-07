#[cfg(debug_assertions)]
mod cli_desktop_acceptance;
mod cmd;
#[cfg(target_os = "macos")]
mod macos_resize_cursor;
mod project_ownership;
pub mod project_reference_store;
#[cfg(target_os = "windows")]
mod custom_drag_drop;
mod project_runtime_bridge;

pub mod ownership_helper {
    pub use crate::project_ownership::{
        acquire_project_ownership, try_acquire_project_ownership, CanonicalProjectPath,
        ProjectOwner, ProjectOwnership, ProjectOwnershipError,
    };
}

use std::sync::{Arc, Mutex, OnceLock};
use tauri::{Manager, State};

#[cfg(target_os = "linux")]
use std::path::Path;

pub static APP_HANDLE: OnceLock<tauri::AppHandle> = OnceLock::new();
#[derive(Default)]
struct PendingOpenFiles(Mutex<Vec<String>>);

pub(crate) fn portable_profile_path() -> Option<std::path::PathBuf> {
    #[cfg(target_os = "windows")]
    {
        let profile = std::env::current_exe().ok()?.parent()?.join("profile");
        profile.is_dir().then_some(profile)
    }
    #[cfg(not(target_os = "windows"))]
    None
}

#[tauri::command]
fn take_pending_open_files(state: State<PendingOpenFiles>) -> Vec<String> {
    let mut guard = state.0.lock().unwrap();
    std::mem::take(&mut *guard)
}

#[tauri::command]
fn write_stdout(content: String) {
    println!("{}", content);
}

#[tauri::command]
fn write_stderr(content: String) {
    eprintln!("{}", content);
}

#[tauri::command]
fn exit(code: i32) {
    std::process::exit(code);
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    // 在 Linux 上禁用 DMA-BUF 渲染器
    // 否则无法在 Linux 上运行
    // 相同的bug: https://github.com/tauri-apps/tauri/issues/10702
    #[cfg(target_os = "linux")]
    {
        if Path::new("/proc/driver/nvidia/gpus").exists() {
            std::env::set_var("__GL_THREADED_OPTIMIZATIONS", "0");
            std::env::set_var("__NV_DISABLE_EXPLICIT_SYNC", "1");
        }
    }

    let mut context = tauri::generate_context!();
    if let Some(profile) = portable_profile_path() {
        use tauri::utils::config::AppDirectoriesOverride;
        context.config_mut().app.app_directories_override = Some(AppDirectoriesOverride::Root(profile));
    }
    let builder = tauri::Builder::default();

    builder
        .manage(PendingOpenFiles::default())
        .manage(Arc::new(
            project_ownership::DesktopProjectOwnershipManager::default(),
        ))
        .manage(cmd::mcp::McpStdioManager::default())
        .plugin(tauri_plugin_fs::init())
        .plugin(tauri_plugin_store::Builder::new().build())
        .plugin(tauri_plugin_http::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_os::init())
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_clipboard_manager::init())
        .setup(|app| {
            #[cfg(target_os = "macos")]
            if let Some(window) = app.get_webview_window("main") {
                macos_resize_cursor::install(&window)?;
            }
            app.manage(project_runtime_bridge::ProjectRuntimeBridgeManager::start(
                app.handle().clone(),
            )?);
            #[cfg(debug_assertions)]
            {
                app.handle().plugin(tauri_plugin_devtools::init())?;
                if let Some(window) = app.handle().get_webview_window("main") {
                    let _ = window.show();
                }
            }
            #[cfg(desktop)]
            {
                app.handle().plugin(tauri_plugin_cli::init())?;
                app.handle().plugin(tauri_plugin_process::init())?;
                app.handle().plugin(tauri_plugin_system_info::init())?;
                app.handle()
                    .plugin(tauri_plugin_window_state::Builder::new().build())?;
                app.handle()
                    .plugin(tauri_plugin_updater::Builder::new().build())?;
                app.handle()
                    .plugin(tauri_plugin_global_shortcut::Builder::new().build())?;
            }
            #[cfg(target_os = "windows")]
            custom_drag_drop::install(app.handle().clone());
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            #[cfg(target_os = "macos")]
            cmd::macos_menu::style_macos_menu_icons,
            cmd::device::get_device_id,
            #[cfg(debug_assertions)]
            cli_desktop_acceptance::load_cli_desktop_acceptance_manifest,
            #[cfg(debug_assertions)]
            cli_desktop_acceptance::write_cli_desktop_acceptance_state,
            #[cfg(debug_assertions)]
            cli_desktop_acceptance::wait_for_cli_desktop_acceptance_completion,
            write_stdout,
            write_stderr,
            exit,
            take_pending_open_files,
            project_ownership::acquire_desktop_project_ownership,
            project_ownership::acquire_desktop_project_ownership_for_save,
            project_ownership::make_desktop_project_ownership_connectable,
            project_ownership::release_desktop_project_ownership,
            project_reference_store::load_project_reference_snapshot,
            project_reference_store::save_project_reference_snapshot,
            project_runtime_bridge::respond_project_runtime_bridge,
            cmd::fs::read_folder_structure,
            cmd::fs::exists,
            cmd::fs::read_folder,
            cmd::fs::read_folder_recursive,
            cmd::fs::delete_file,
            cmd::fs::read_text_file,
            cmd::fs::read_file_base64,
            cmd::fs::write_text_file,
            cmd::fs::write_file_base64,
            cmd::fs::create_folder,
            cmd::shell::run_command,
            cmd::device::get_distribution,
            #[cfg(desktop)]
            cmd::mcp::mcp_stdio_start,
            #[cfg(desktop)]
            cmd::mcp::mcp_stdio_list_tools,
            #[cfg(desktop)]
            cmd::mcp::mcp_stdio_call_tool,
            #[cfg(desktop)]
            cmd::mcp::mcp_stdio_stop,
        ])
        .run(context)
        .expect("error while running tauri application");
}
