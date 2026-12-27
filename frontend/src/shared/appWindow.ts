// The window has no frame of its own: the title bar of the app moves it and closes it.
import { Browser, Dialogs, Window } from '@wailsio/runtime'

type Host = {
  chrome?: { webview?: unknown }
  webkit?: { messageHandlers?: { external?: unknown } }
}

const { chrome, webkit } = window as Host

/** Whether the app has a window, and is not in a browser, which has its own controls. */
export const hasAppWindow = Boolean(chrome?.webview ?? webkit?.messageHandlers?.external)

export const appWindow = {
  minimize: () => Window.Minimise(),
  toggleMaximized: () => Window.ToggleMaximise(),
  isMaximized: () => Window.IsMaximised(),
  close: () => Window.Close(),
  setTitle: (title: string) => Window.SetTitle(title),
}

/** Asks for a folder with the dialog of Windows. It returns nothing if the user closes it. */
export async function chooseFolder(title: string): Promise<string> {
  try {
    return await Dialogs.OpenFile({ Title: title, CanChooseDirectories: true, CanChooseFiles: false })
  } catch (cause) {
    // Closing it is an error for Wails.
    if (String(cause).includes('cancelled')) return ''
    throw cause
  }
}

/** Opens a page of another site in the browser of the user, and not in the window of the app. */
export async function openPage(url: string): Promise<void> {
  if (hasAppWindow) await Browser.OpenURL(url)
  else window.open(url, '_blank', 'noopener')
}
