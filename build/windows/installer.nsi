; The installer of the app, which `wails3 task build:installer` makes from bin/pos.exe.
Unicode true
!include MUI2.nsh
!include x64.nsh
!include FileFunc.nsh
!include WordFunc.nsh
!include nsDialogs.nsh

; As in info.json, which is what Windows shows.
!define NAME "Sectile POS"
!define HOME_PAGE "https://github.com/ichoco-milk/Sectile-POS"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${NAME}"
!define WEBVIEW2_KEY "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!getdllversion /productversion "..\..\bin\pos.exe" VERSION_

!define VERSION "${VERSION_1}.${VERSION_2}.${VERSION_3}"

; What the first page says and what its button does, which depend on the version that there is.
Var WelcomeTitle
Var WelcomeText
Var WelcomeButton
; Whether the app runs it to update itself, with /update. Then it asks nothing, and opens the app again at the end.
Var IsUpdating
; The data of the user who uninstalls, and what the window keeps beside it: the preferences and the sale that is being made.
Var DataDir
Var WindowDataDir
Var DataSize
Var DeleteDataBox
Var DeletesData

Name "${NAME}"
OutFile "..\..\bin\pos-installer.exe"
InstallDir "$PROGRAMFILES64\${NAME}"
; For its folder, and for the firewall.
RequestExecutionLevel admin
SetCompressor /SOLID lzma
ManifestDPIAware true
; If the app is open its file cannot be replaced, and skipping it would leave the old version.
AllowSkipFiles off
BrandingText "${HOME_PAGE}"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_WELCOMEPAGE_TITLE "$WelcomeTitle"
!define MUI_WELCOMEPAGE_TEXT "$WelcomeText"
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipWelcome
!define MUI_PAGE_CUSTOMFUNCTION_SHOW ShowWelcome
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_PAGE_CUSTOMFUNCTION_PRE OpenUpdated
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
UninstPage custom un.ShowData un.LeaveData
!insertmacro MUI_UNPAGE_INSTFILES
; It speaks the language of Windows, and the first of these if that is another one.
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Spanish"

LangString INSTALL_TITLE ${LANG_ENGLISH} "Install ${NAME} ${VERSION}"
LangString INSTALL_TITLE ${LANG_SPANISH} "Instalar ${NAME} ${VERSION}"
LangString INSTALL_TEXT ${LANG_ENGLISH} "It takes up $1 on this PC."
LangString INSTALL_TEXT ${LANG_SPANISH} "Ocupa $1 en esta PC."
LangString INSTALL_BUTTON ${LANG_ENGLISH} "&Install"
LangString INSTALL_BUTTON ${LANG_SPANISH} "&Instalar"
LangString UPDATE_TITLE ${LANG_ENGLISH} "Update ${NAME} to ${VERSION}"
LangString UPDATE_TITLE ${LANG_SPANISH} "Actualizar ${NAME} a ${VERSION}"
LangString UPDATE_TEXT ${LANG_ENGLISH} "This PC has version $0. Your products, sales and settings stay as they are.$\r$\n$\r$\nClose ${NAME} before going on.$\r$\n$\r$\nIt takes up $1 on this PC."
LangString UPDATE_TEXT ${LANG_SPANISH} "Esta PC tiene la versión $0. Tus productos, ventas y configuración quedan como están.$\r$\n$\r$\nCerrá ${NAME} antes de seguir.$\r$\n$\r$\nOcupa $1 en esta PC."
LangString UPDATE_BUTTON ${LANG_ENGLISH} "&Update"
LangString UPDATE_BUTTON ${LANG_SPANISH} "&Actualizar"
LangString REINSTALL_TITLE ${LANG_ENGLISH} "${NAME} ${VERSION} is already installed"
LangString REINSTALL_TITLE ${LANG_SPANISH} "${NAME} ${VERSION} ya está instalado"
LangString REINSTALL_TEXT ${LANG_ENGLISH} "You can install it again if it does not work well. Your products, sales and settings stay as they are.$\r$\n$\r$\nClose ${NAME} before going on.$\r$\n$\r$\nIt takes up $1 on this PC."
LangString REINSTALL_TEXT ${LANG_SPANISH} "Podés reinstalarlo si no anda bien. Tus productos, ventas y configuración quedan como están.$\r$\n$\r$\nCerrá ${NAME} antes de seguir.$\r$\n$\r$\nOcupa $1 en esta PC."
LangString REINSTALL_BUTTON ${LANG_ENGLISH} "&Reinstall"
LangString REINSTALL_BUTTON ${LANG_SPANISH} "&Reinstalar"
LangString NEWER_INSTALLED ${LANG_ENGLISH} "This PC has version $0 of ${NAME}, which is newer than this one (${VERSION}). The older one may not be able to open your data, so nothing was changed."
LangString NEWER_INSTALLED ${LANG_SPANISH} "Esta PC tiene la versión $0 de ${NAME}, que es más nueva que esta (${VERSION}). La más vieja puede no poder abrir tus datos, así que no se cambió nada."
LangString APP_IS_OPEN ${LANG_ENGLISH} "${NAME} is open. Close it and choose Retry."
LangString APP_IS_OPEN ${LANG_SPANISH} "${NAME} está abierto. Cerralo y elegí Reintentar."

LangString DATA_TITLE ${LANG_ENGLISH} "Your data"
LangString DATA_TITLE ${LANG_SPANISH} "Tus datos"
LangString DATA_SUBTITLE ${LANG_ENGLISH} "They stay on this PC unless you choose to delete them."
LangString DATA_SUBTITLE ${LANG_SPANISH} "Quedan en esta PC, salvo que elijas borrarlos."
LangString DELETE_DATA ${LANG_ENGLISH} "Also &delete all the data ($DataSize)"
LangString DELETE_DATA ${LANG_SPANISH} "&Borrar también todos los datos ($DataSize)"
LangString DATA_TEXT ${LANG_ENGLISH} "They are the products, the sales, the settings, the key for ARCA and the automatic copies of this user of Windows, in:$\r$\n$DataDir$\r$\n$\r$\nThe backups in the folder that you chose in the app are not deleted."
LangString DATA_TEXT ${LANG_SPANISH} "Son los productos, las ventas, la configuración, la clave de ARCA y las copias automáticas de este usuario de Windows, en:$\r$\n$DataDir$\r$\n$\r$\nLas copias de seguridad de la carpeta que elegiste en la app no se borran."
LangString CONFIRM_DELETE ${LANG_ENGLISH} "Delete all the data ($DataSize)? Without a backup in another place, the products and the sales cannot be recovered."
LangString CONFIRM_DELETE ${LANG_SPANISH} "¿Borrar todos los datos ($DataSize)? Sin una copia de seguridad en otro lugar, los productos y las ventas no se pueden recuperar."
LangString DATA_IN_USE ${LANG_ENGLISH} "The data is in use. Close ${NAME} and choose Retry, or Cancel to keep it."
LangString DATA_IN_USE ${LANG_SPANISH} "Los datos están en uso. Cerrá ${NAME} y elegí Reintentar, o Cancelar para conservarlos."
LangString WAITING_FOR_APP ${LANG_ENGLISH} "Waiting for ${NAME} to close"
LangString WAITING_FOR_APP ${LANG_SPANISH} "Esperando a que se cierre ${NAME}"
LangString OPENING_FIREWALL ${LANG_ENGLISH} "Allowing the other PCs to connect"
LangString OPENING_FIREWALL ${LANG_SPANISH} "Permitiendo que las otras PCs se conecten"
LangString GETTING_WEBVIEW2 ${LANG_ENGLISH} "Downloading WebView2, from Microsoft. It may take a few minutes"
LangString GETTING_WEBVIEW2 ${LANG_SPANISH} "Descargando WebView2, que es de Microsoft. Puede tardar unos minutos"
LangString WEBVIEW2_FAILED ${LANG_ENGLISH} "WebView2 could not be installed, and ${NAME} does not open without it. Connect the PC to the internet and install it again."
LangString WEBVIEW2_FAILED ${LANG_SPANISH} "No se pudo instalar WebView2, y sin eso ${NAME} no abre. Conectá la PC a internet y volvé a instalarlo."

; Turns the kilobytes in $0 into a text such as "18 MB" or "5.2 GB", in $1.
!macro FORMAT_SIZE PREFIX
Function ${PREFIX}FormatSize
  Push $2
  IntOp $1 $0 + 1023
  IntOp $1 $1 / 1024
  ${If} $1 < 1024
    StrCpy $1 "$1 MB"
  ${Else}
    IntOp $2 $1 % 1024
    IntOp $2 $2 * 10
    IntOp $2 $2 / 1024
    IntOp $1 $1 / 1024
    ${If} $LANGUAGE == ${LANG_ENGLISH}
      StrCpy $1 "$1.$2 GB"
    ${Else}
      StrCpy $1 "$1,$2 GB"
    ${EndIf}
  ${EndIf}
  Pop $2
FunctionEnd
!macroend
!insertmacro FORMAT_SIZE ""
!insertmacro FORMAT_SIZE "un."

Section "" APP
  SetShellVarContext all
  SetRegView 64
  SetOutPath $INSTDIR
  ; Windows does not let anybody write in a program that is open. The one that is updated makes a last copy of the data
  ; before it ends, so it has a minute.
  StrCpy $1 0
  ${Do}
    ${IfNot} ${FileExists} "$INSTDIR\pos.exe"
      ${ExitDo}
    ${EndIf}
    ClearErrors
    FileOpen $0 "$INSTDIR\pos.exe" a
    ${IfNot} ${Errors}
      FileClose $0
      ${ExitDo}
    ${EndIf}
    ${If} $IsUpdating == 1
    ${AndIf} $1 < 120
      ${If} $1 == 0
        DetailPrint "$(WAITING_FOR_APP)"
      ${EndIf}
      IntOp $1 $1 + 1
      Sleep 500
      ${Continue}
    ${EndIf}
    ${If} ${Cmd} `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(APP_IS_OPEN)" /SD IDCANCEL IDCANCEL`
      Abort
    ${EndIf}
  ${Loop}
  File "..\..\bin\pos.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\pos.exe"
  CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\pos.exe"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayName" "${NAME}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "URLInfoAbout" "${HOME_PAGE}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "URLUpdateInfo" "${HOME_PAGE}/releases"
  SectionGetSize ${APP} $0
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "EstimatedSize" $0
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\pos.exe"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'

  ; If it fails, the app offers it again.
  DetailPrint "$(OPENING_FIREWALL)"
  nsExec::ExecToLog '"$INSTDIR\pos.exe" open-firewall'
  Pop $0

SectionEnd

; Apart, so that it does not count in the size of the app.
Section
  SetRegView 64
  ; What shows the window of the app. Windows 11 has it, and almost every Windows 10.
  ; Once it is removed, its version may stay there as 0.0.0.0.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WEBVIEW2_KEY}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\${WEBVIEW2_KEY}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    DetailPrint "$(GETTING_WEBVIEW2)"
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "..\..\bin\MicrosoftEdgeWebview2Setup.exe"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $0
    ${If} $0 <> 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(WEBVIEW2_FAILED)" /SD IDOK
    ${EndIf}
  ${EndIf}
SectionEnd

Function .onInit
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/update" $1
  ${IfNot} ${Errors}
    StrCpy $IsUpdating 1
  ${EndIf}

  SectionGetSize ${APP} $0
  Call FormatSize
  StrCpy $WelcomeTitle "$(INSTALL_TITLE)"
  StrCpy $WelcomeText "$(INSTALL_TEXT)"
  StrCpy $WelcomeButton "$(INSTALL_BUTTON)"

  ClearErrors
  GetDLLVersion /ProductVersion "$INSTDIR\pos.exe" $2 $3
  ${If} ${Errors}
    Return
  ${EndIf}
  IntOp $4 $2 >> 16
  IntOp $4 $4 & 0xFFFF
  IntOp $5 $2 & 0xFFFF
  IntOp $6 $3 >> 16
  IntOp $6 $6 & 0xFFFF
  StrCpy $0 "$4.$5.$6"
  ${VersionCompare} "$0" "${VERSION}" $2
  ${If} $2 == 1
    ; The migrations of the data only go forward.
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(NEWER_INSTALLED)" /SD IDOK
    SetErrorLevel 2
    Quit
  ${ElseIf} $2 == 2
    StrCpy $WelcomeTitle "$(UPDATE_TITLE)"
    StrCpy $WelcomeText "$(UPDATE_TEXT)"
    StrCpy $WelcomeButton "$(UPDATE_BUTTON)"
  ${Else}
    StrCpy $WelcomeTitle "$(REINSTALL_TITLE)"
    StrCpy $WelcomeText "$(REINSTALL_TEXT)"
    StrCpy $WelcomeButton "$(REINSTALL_BUTTON)"
  ${EndIf}
FunctionEnd

Function SkipWelcome
  ${If} $IsUpdating == 1
    Abort
  ${EndIf}
FunctionEnd

Function OpenUpdated
  ${If} $IsUpdating == 1
    ; Explorer opens it as the user. From here it would run as an administrator.
    Exec '"$WINDIR\explorer.exe" "$INSTDIR\pos.exe"'
    Abort
  ${EndIf}
FunctionEnd

Function ShowWelcome
  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:$WelcomeButton"
FunctionEnd

Function un.onInit
  ; As in main.go, and as WebView2 names the folder of a program.
  StrCpy $DataDir "$APPDATA\POS"
  StrCpy $WindowDataDir "$APPDATA\pos.exe"
  StrCpy $DeletesData ${BST_UNCHECKED}
FunctionEnd

; Adds to $0 the kilobytes of what is in the folder $1. GetSize, of NSIS, is wrong with a file of 4 GB or more.
Function un.AddSize
  Push $1
  Push $2
  Push $3
  Push $4
  FindFirst $2 $3 "$1\*.*"
  ${DoWhile} $3 != ""
    ${If} $3 != "."
    ${AndIf} $3 != ".."
      ${If} ${FileExists} "$1\$3\*.*"
        Push $1
        StrCpy $1 "$1\$3"
        Call un.AddSize
        Pop $1
      ${Else}
        ; It fills a WIN32_FILE_ATTRIBUTE_DATA, whose size is in two halves.
        System::Call '*(&i28, i 0, i 0) p .r4'
        System::Call 'kernel32::GetFileAttributesEx(t "$1\$3", i 0, p r4)'
        Push $5
        Push $6
        System::Call '*$4(&i28, i .r5, i .r6)'
        System::Free $4
        ; A half is 4 GB, which are 4194304 KB.
        IntOp $5 $5 * 4194304
        IntOp $6 $6 >>> 10
        IntOp $0 $0 + $5
        IntOp $0 $0 + $6
        Pop $6
        Pop $5
      ${EndIf}
    ${EndIf}
    FindNext $2 $3
  ${Loop}
  FindClose $2
  Pop $4
  Pop $3
  Pop $2
  Pop $1
FunctionEnd

Function un.ShowData
  ${IfNot} ${FileExists} "$DataDir\*.*"
    Abort
  ${EndIf}
  StrCpy $0 0
  StrCpy $1 $DataDir
  Call un.AddSize
  StrCpy $1 $WindowDataDir
  Call un.AddSize
  Call un.FormatSize
  StrCpy $DataSize $1

  !insertmacro MUI_HEADER_TEXT "$(DATA_TITLE)" "$(DATA_SUBTITLE)"
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateCheckbox} 0 0 100% 12u "$(DELETE_DATA)"
  Pop $DeleteDataBox
  ${NSD_SetState} $DeleteDataBox $DeletesData
  ${NSD_CreateLabel} 12u 18u -12u 80u "$(DATA_TEXT)"
  Pop $0
  nsDialogs::Show
FunctionEnd

Function un.LeaveData
  ${NSD_GetState} $DeleteDataBox $DeletesData
  ${If} $DeletesData == ${BST_CHECKED}
  ${AndIf} ${Cmd} `MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$(CONFIRM_DELETE)" IDNO`
    Abort
  ${EndIf}
FunctionEnd

; Deletes the folder in $0 whole or, if something in it is in use and the user gives up, not at all. A folder with an
; open file cannot be renamed, so that is tried first.
Function un.DeleteFolder
  ${IfNot} ${FileExists} "$0\*.*"
    Return
  ${EndIf}
  RMDir /r "$0-deleted"
  ${Do}
    ClearErrors
    Rename "$0" "$0-deleted"
    ${IfNot} ${Errors}
      ${ExitDo}
    ${EndIf}
    ${If} ${Cmd} `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(DATA_IN_USE)" /SD IDCANCEL IDCANCEL`
      Return
    ${EndIf}
  ${Loop}
  RMDir /r "$0-deleted"
FunctionEnd

; The data stays, unless the user chose to delete it. A silent uninstall never does.
Section Uninstall
  SetShellVarContext all
  SetRegView 64
  ; With the app open, its file cannot be deleted.
  ${Do}
    ClearErrors
    Delete "$INSTDIR\pos.exe"
    ${IfNot} ${Errors}
      ${ExitDo}
    ${EndIf}
    ${If} ${Cmd} `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(APP_IS_OPEN)" /SD IDCANCEL IDCANCEL`
      Abort
    ${EndIf}
  ${Loop}
  nsExec::Exec 'netsh advfirewall firewall delete rule name=all dir=in program="$INSTDIR\pos.exe"'
  Pop $0
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$DESKTOP\${NAME}.lnk"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "${UNINSTALL_KEY}"

  ${If} $DeletesData == ${BST_CHECKED}
    StrCpy $0 $DataDir
    Call un.DeleteFolder
    StrCpy $0 $WindowDataDir
    Call un.DeleteFolder
  ${EndIf}
SectionEnd
