; The installer of the app, which `wails3 task build:installer` makes from bin/pos.exe.
Unicode true
!include MUI2.nsh
!include x64.nsh

; As in info.json, which is what Windows shows.
!define NAME "Sectile POS"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${NAME}"
!define WEBVIEW2_KEY "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!getdllversion /productversion "..\..\bin\pos.exe" VERSION_

Name "${NAME}"
OutFile "..\..\bin\pos-installer.exe"
InstallDir "$PROGRAMFILES64\${NAME}"
; For its folder, and for the firewall.
RequestExecutionLevel admin
SetCompressor /SOLID lzma
ManifestDPIAware true
; If the app is open its file cannot be replaced, and skipping it would leave the old version.
AllowSkipFiles off

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Spanish"

Section
  SetShellVarContext all
  SetRegView 64
  SetOutPath $INSTDIR
  File "..\..\bin\pos.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\pos.exe"
  CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\pos.exe"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayName" "${NAME}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION_1}.${VERSION_2}.${VERSION_3}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\pos.exe"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'

  ; If it fails, the app offers it again.
  DetailPrint "Permitiendo que las otras PCs se conecten"
  nsExec::ExecToLog '"$INSTDIR\pos.exe" open-firewall'
  Pop $0

  ; What shows the window of the app. Windows 11 has it, and almost every Windows 10.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WEBVIEW2_KEY}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WEBVIEW2_KEY}" "pv"
  ${EndIf}
  ${If} $0 == ""
    DetailPrint "Descargando WebView2, que es de Microsoft. Puede tardar unos minutos"
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "..\..\bin\MicrosoftEdgeWebview2Setup.exe"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $0
    ${If} $0 <> 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "No se pudo instalar WebView2, y sin eso ${NAME} no abre. Conectá la PC a internet y volvé a instalarlo." /SD IDOK
    ${EndIf}
  ${EndIf}
SectionEnd

; It never touches the data, which is in the folder of each user.
Section Uninstall
  SetShellVarContext all
  SetRegView 64
  ; With the app open, its file cannot be deleted.
  ClearErrors
  Delete "$INSTDIR\pos.exe"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Cerrá ${NAME} y volvé a desinstalarlo." /SD IDOK
    Abort
  ${EndIf}
  nsExec::Exec 'netsh advfirewall firewall delete rule name=all dir=in program="$INSTDIR\pos.exe"'
  Pop $0
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$DESKTOP\${NAME}.lnk"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "${UNINSTALL_KEY}"
SectionEnd
