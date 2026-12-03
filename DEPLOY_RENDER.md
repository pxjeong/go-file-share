# Render에 배포하기: 처음부터 따라 하는 순서

이 문서는 Go 파일 공유 서버를 외부에서 접속할 수 있게 배포하는 방법입니다. Render가 제공하는 `https://서비스이름.onrender.com` 주소를 사용하므로 별도의 도메인 구매는 필요하지 않습니다.

**비용 확인:** 업로드 파일을 재배포와 재시작 뒤에도 보관하려면 Render의 유료 웹 서비스와 영구 디스크가 필요합니다. Render 무료 웹 서비스의 로컬 파일은 재시작·재배포·유휴 상태 전환 때 사라집니다. 결제 전에 Render 화면의 현재 예상 요금을 확인하세요.

## 0. 배포용 코드 준비

이 폴더의 최신 `main.go`는 Render가 제공하는 `PORT`를 읽어 `0.0.0.0`에서 서버를 실행합니다. 로컬에서는 기존처럼 `127.0.0.1:8080`에서 실행합니다. Render의 `RENDER_EXTERNAL_URL`을 사용해 공유 링크 주소를 만들 수 있습니다.

GitHub 저장소에 올릴 파일은 `go.mod`, `main.go`, `main_test.go`, `.gitignore`, `README.md`입니다. `data/uploads/`와 실제 업로드 비밀번호는 올리지 마세요.

## 1. GitHub 저장소 만들기

1. GitHub에서 새 저장소를 만듭니다. 예: `go-file-share`.
2. 저장소의 최상위 위치에 위 파일들을 올립니다. GitHub 화면에서 `main.go`가 저장소를 열자마자 보이면 맞습니다.
3. 파일이 `fileshare/fileshare/main.go`처럼 한 단계 더 안으로 들어갔다면 Render의 Root Directory를 그 폴더로 지정해야 합니다. 처음에는 저장소 최상위에 올리는 편이 쉽습니다.

## 2. Render 웹 서비스 만들기

1. [Render 대시보드](https://dashboard.render.com/)에서 **New → Web Service**를 선택합니다.
2. GitHub 계정을 연결하고 방금 만든 `go-file-share` 저장소를 선택합니다.
3. **Language: Go**, **Build Command: `go build -o app .`**, **Start Command: `./app`**로 설정합니다.
4. 업로드 파일 보관을 위해 **영구 디스크를 붙일 수 있는 유료 인스턴스**를 선택합니다. 화면의 예상 요금을 확인합니다.
5. 디스크를 추가하고 **Mount Path: `/var/data`**로 설정합니다. 용량은 필요에 맞게 가장 작은 값부터 시작합니다.
6. 환경 변수(Environment Variables)를 추가합니다.

| Key | Value | 의미 |
| --- | --- | --- |
| `UPLOAD_KEY` | 직접 만든 새롭고 긴 비밀번호 | 업로드 권한 확인. 블로그나 GitHub에 공개하지 않음 |
| `UPLOAD_DIR` | `/var/data/uploads` | 영구 디스크 안의 파일 저장 폴더 |

`PORT`와 `RENDER_EXTERNAL_URL`은 Render가 설정합니다. 별도 도메인을 연결하지 않는다면 `PUBLIC_BASE_URL`은 비워 둡니다. 별도 도메인을 연결한 뒤에는 `PUBLIC_BASE_URL=https://내도메인`을 설정할 수 있습니다.

7. **Deploy Web Service**를 눌러 배포하고 로그에 서비스가 실행 중이라는 메시지가 나오는지 확인합니다. Render가 `https://서비스이름.onrender.com` 주소를 보여줍니다.

## 3. 외부 접속 확인

1. 컴퓨터의 로컬 주소가 아닌 Render의 `https://...onrender.com` 주소를 엽니다.
2. 휴대전화의 Wi-Fi를 끄고 모바일 데이터로 같은 주소를 열어 봅니다.
3. 웹 화면에서 작은 테스트 파일을 업로드하고, 반환된 공유 링크로 다운로드합니다.
4. 다른 컴퓨터나 PowerShell에서도 `curl.exe`로 업로드와 다운로드를 시험합니다. 아래 `https://서비스이름.onrender.com`은 실제 주소로 바꿉니다.

```powershell
$env:UPLOAD_KEY = 'Render에-설정한-실제-비밀번호'
Set-Content -LiteralPath sample.txt -Value 'Hello from Go' -Encoding utf8
$url = curl.exe -fsS -H "X-Upload-Key: $env:UPLOAD_KEY" -F "file=@sample.txt" https://서비스이름.onrender.com/upload
$url
curl.exe -fL -o downloaded.txt $url.Trim()
Get-FileHash sample.txt, downloaded.txt -Algorithm SHA256
```

두 SHA-256 값이 같으면 다운로드한 내용과 원본이 같습니다. 비밀번호 값이 보이는 명령 화면은 블로그에 그대로 올리지 마세요. 스크린샷에는 비밀번호를 가리고 올립니다.

## 4. 블로그와 제출 글 수정

기존 글의 **외부에서 접속을 하려면?** 아래에 다음 내용을 실제 결과로 채워 넣습니다.

> ### 배포 및 외부 접속 확인
> 서비스 주소: **[실제 `https://...onrender.com` 링크]**  
> Render의 Go 웹 서비스에 배포하고 업로드 폴더를 영구 디스크에 연결했다. **[실제 날짜]**에 모바일 데이터로 서비스에 접속하여 파일을 업로드하고 공유 링크로 다운로드했다. PowerShell의 `curl.exe`에서도 업로드와 다운로드를 확인했으며, 원본과 받은 파일의 SHA-256 값이 같았다.  
> **[실제 화면 및 결과 스크린샷]**

실제 서비스를 열기 전에는 위 문단을 완료한 것처럼 게시하지 마세요. 외부 접속과 다운로드를 확인한 다음 운영자에게 수정한 글 주소를 멘션하세요.

## 참고 문서

- [Render: Go 서버 배포](https://render.com/docs/deploy-go-nethttp)
- [Render: 웹 서비스의 PORT와 HTTPS](https://render.com/docs/web-services)
- [Render: 영구 디스크](https://render.com/docs/disks)
- [Render: 무료 서비스에서 파일이 사라지는 경우](https://render.com/docs/free)

