; Soryvu Windows x64 per-machine installer (installs into C:\Program Files\Soryvu).
; Built by scripts/build-soryvu.ps1 via makensis with:
;   /DVERSION=0.6.0 /DSRC_DIR=... /DOUT_FILE=...

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma

!ifndef VERSION
  !error "VERSION must be defined"
!endif
!ifndef SRC_DIR
  !error "SRC_DIR must be defined"
!endif
!ifndef OUT_FILE
  !error "OUT_FILE must be defined"
!endif

!define APP_NAME "Soryvu"
!define APP_ID "local.soryvu.desktop"
!define APP_EXE "Soryvu.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP_ID}"

Name "${APP_NAME}"
OutFile "${OUT_FILE}"
InstallDir "$PROGRAMFILES64\${APP_NAME}"
InstallDirRegKey HKLM "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel admin
BrandingText " "

!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Buat pintasan Desktop"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut

!include "MUI2.nsh"
!include "FileFunc.nsh"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Indonesian"

Function .onInit
  SetRegView 64
  SetShellVarContext all
  ReadRegStr $0 HKLM "${UNINSTALL_KEY}" "InstallLocation"
  StrCmp $0 "" +2 0
    StrCpy $INSTDIR $0
FunctionEnd

Function un.onInit
  SetRegView 64
  SetShellVarContext all
FunctionEnd

Function StopRunningApp
  System::Call 'kernel32::SetEnvironmentVariable(t "SORYVU_DIR", t "$INSTDIR\${APP_EXE}")'
  System::Call 'kernel32::SetEnvironmentVariable(t "SORYVU_OLD", t "$R0\${APP_EXE}")'
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -Command "Get-Process -Name Soryvu -ErrorAction SilentlyContinue | Where-Object { $$_.Path -eq $$env:SORYVU_DIR -or ($$env:SORYVU_OLD -and $$_.Path -eq $$env:SORYVU_OLD) } | Stop-Process -Force -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 400; exit 0"'
FunctionEnd

Function un.StopRunningApp
  System::Call 'kernel32::SetEnvironmentVariable(t "SORYVU_DIR", t "$INSTDIR\${APP_EXE}")'
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -Command "Get-Process -Name Soryvu -ErrorAction SilentlyContinue | Where-Object { $$_.Path -eq $$env:SORYVU_DIR } | Stop-Process -Force -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 400; exit 0"'
FunctionEnd

; Safely remove a legacy per-user installation under %LOCALAPPDATA%\Programs\Soryvu
; without ever executing a binary from a user-writable folder as administrator.
; Only clears HKCU registration once legacy executables are confirmed gone.
Function RemoveLegacyPerUserInstall
  StrCpy $R0 "$LOCALAPPDATA\Programs\${APP_NAME}"
  StrCmp $R0 $INSTDIR done 0

  ; Refuse to touch $R0 if it is a symlink or junction (reparse point).
  System::Call 'kernel32::SetEnvironmentVariable(t "SORYVU_OLD_DIR", t "$R0")'
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -Command "if (Test-Path -LiteralPath $$env:SORYVU_OLD_DIR) { if ((Get-Item -LiteralPath $$env:SORYVU_OLD_DIR -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) { exit 2 } } exit 0"'
  Pop $R1
  StrCmp $R1 "0" 0 skip_legacy

  StrCpy $R2 0
  IfFileExists "$R0\${APP_EXE}" 0 +2
    StrCpy $R2 1
  IfFileExists "$R0\Uninstall.exe" 0 +2
    StrCpy $R2 1

  StrCmp $R2 "0" clear_reg 0
    DetailPrint "Menghapus berkas instalasi lama di $R0..."
    Call StopRunningApp
    Delete "$R0\${APP_EXE}"
    Delete "$R0\icon.png"
    Delete "$R0\Uninstall.exe"
    RMDir "$R0"

  ; Confirm legacy binaries are actually gone before clearing HKCU metadata.
  IfFileExists "$R0\${APP_EXE}" skip_legacy 0
  IfFileExists "$R0\Uninstall.exe" skip_legacy 0

  clear_reg:
    ReadRegStr $R3 HKCU "${UNINSTALL_KEY}" "InstallLocation"
    StrCmp $R3 "" done 0
    StrCmp $R3 $R0 0 done
    SetShellVarContext current
    Delete "$SMPROGRAMS\${APP_NAME}.lnk"
    Delete "$DESKTOP\${APP_NAME}.lnk"
    SetShellVarContext all
    DeleteRegKey HKCU "${UNINSTALL_KEY}"
    Goto done

  skip_legacy:
    DetailPrint "Pembersihan instalasi lama dilewati; entri HKCU dipertahankan."

  done:
    StrCpy $R0 ""
FunctionEnd

Function CreateDesktopShortcut
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
FunctionEnd

Section "Install"
  SetRegView 64
  SetShellVarContext all
  Call RemoveLegacyPerUserInstall
  Call StopRunningApp

  SetOutPath "$INSTDIR"
  File "${SRC_DIR}\${APP_EXE}"
  File /nonfatal "${SRC_DIR}\icon.png"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortCut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"

  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "Publisher" "Kyuzan0"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKLM "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetRegView 64
  SetShellVarContext all
  Call un.StopRunningApp

  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$DESKTOP\${APP_NAME}.lnk"
  DeleteRegKey HKLM "${UNINSTALL_KEY}"

  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\icon.png"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
