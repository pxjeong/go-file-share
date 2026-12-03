# Go 파일 공유 서비스

Go 표준 라이브러리만 사용하는 작은 파일 공유 서버입니다. 웹 화면과 `curl`이 같은 업로드 API를 사용합니다.

## 준비

1. [Go 공식 설치 안내](https://go.dev/doc/install)에 따라 Go를 설치합니다.
2. PowerShell을 새로 열고 `go version`이 출력되는지 확인합니다.
3. 이 `fileshare` 폴더를 작업할 위치에 복사합니다.

## 로컬 실행 (PowerShell)

```powershell
cd C:\fileshare
$env:UPLOAD_KEY = 'local-test-key-12345'
go run .
```

`http://localhost:8080`을 엽니다. 터미널을 열어 둔 상태에서 사용하고, 종료할 때는 `Ctrl+C`를 누릅니다. `go.mod`가 이미 있으므로 `go mod init`을 다시 실행하지 않습니다.

`UPLOAD_KEY`는 업로드를 허용할 사람만 아는 비밀번호입니다. 인터넷에 배포할 때는 충분히 긴 새 값을 사용하고, 소스 코드나 블로그에 공개하지 마세요.

## 웹 업로드

1. 첫 화면에서 `.png`, `.jpg`, `.pdf`, `.txt` 중 하나를 고릅니다.
2. `UPLOAD_KEY`에 설정한 비밀번호를 입력합니다.
3. 업로드를 누릅니다. 화면에 나타나는 공유 링크를 열면 파일이 다운로드됩니다.

## curl 업로드·다운로드 (PowerShell)

다른 PowerShell 창을 열고 아래처럼 실행합니다. Windows PowerShell의 `curl` 별칭을 피하려고 `curl.exe`를 사용합니다.

```powershell
cd C:\fileshare
$env:UPLOAD_KEY = 'local-test-key-12345'
Set-Content -LiteralPath sample.txt -Value 'Hello from Go' -Encoding utf8
$url = curl.exe -fsS -H "X-Upload-Key: $env:UPLOAD_KEY" -F "file=@sample.txt" http://localhost:8080/upload
$url
curl.exe -fL -o downloaded.txt $url.Trim()
Get-FileHash sample.txt, downloaded.txt -Algorithm SHA256
```

두 파일의 SHA-256 해시가 같으면 다운로드 결과가 업로드 원본과 같습니다. `curl.exe`로 큰 파일 등을 시험할 때는 `-f`를 빼면 서버의 오류 문구를 볼 수 있습니다.

## 주소와 저장 방식

- `GET /`: 업로드 화면
- `POST /upload`: 업로드 비밀번호 및 파일 검사 후 저장, 공유 링크 반환
- `GET /f/{name}`: 저장된 파일 다운로드
- 저장 위치: 기본적으로 `data/uploads` (`UPLOAD_DIR`로 변경 가능)
- 저장 이름: 사용자가 보낸 파일 이름 대신 암호학적 난수 16바이트의 32자리 16진수 ID와 확장자
- 공유 링크: 기본적으로 `http://localhost:8080/f/...` (`PUBLIC_BASE_URL`로 변경 가능)

서버는 요청의 `Host` 헤더로 공유 주소를 만들지 않습니다. Render에서는 `RENDER_EXTERNAL_URL`을 자동으로 사용합니다. 별도 도메인을 연결한다면 `PUBLIC_BASE_URL=https://실제도메인`을 지정합니다.

## 적용한 검사

- HTTP 요청 최대 11 MiB, 실제 파일 최대 10 MiB
- `.png`, `.jpg`, `.pdf`, `.txt` 확장자 허용
- 파일 앞부분에서 감지한 MIME 타입과 확장자 비교
- 원본 파일명에서 경로 구분자와 제어 문자 거부
- 새 저장 이름을 무작위로 생성하고 기존 파일 덮어쓰기 방지
- 공유 URL의 파일명 형식을 정규식으로 검사
- 응답을 첨부파일로 제공하고 `nosniff` 헤더 설정

MIME 감지는 완전한 악성 파일 판별이 아닙니다. PDF 안의 복잡한 내용이나 악성 코드를 검사하지 않으며, 전체 저장 용량 제한·업로드 횟수 제한·링크 만료·삭제 기능도 아직 없습니다. 공개 링크를 아는 사람은 비밀번호 없이 다운로드할 수 있으므로 민감한 파일은 올리지 마세요.

## 외부 배포 예시

처음 배포한다면 [DEPLOY_RENDER.md](DEPLOY_RENDER.md)의 단계별 안내를 먼저 보세요. Render가 제공하는 HTTPS 주소를 사용할 수 있습니다. 업로드 파일을 재시작 뒤에도 보관하려면 유료 인스턴스와 영구 디스크가 필요합니다.

Go 서버는 서버 컴퓨터의 `127.0.0.1:8080`에서 실행합니다. 도메인으로 들어온 HTTPS 요청을 같은 컴퓨터의 Go 서버에 전달하도록 역방향 프록시를 설정합니다. 예를 들어 Caddyfile은 다음과 같습니다.

```caddyfile
files.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

실제 도메인을 사용하고 DNS와 방화벽을 설정해야 합니다. 서버에서는 `PUBLIC_BASE_URL=https://files.example.com`을 지정하고, `UPLOAD_DIR`은 지속적으로 보관되는 디스크의 전용 폴더로 지정하세요. 파일 업로드가 가능한 서버이므로 실제 배포 전에는 업로드 빈도·전체 저장 용량 제한도 추가하는 편이 좋습니다.

이 저장소는 배포하지 않았습니다. 블로그에 실제 외부 접속 링크를 넣기 전에 다른 네트워크에서 웹과 `curl` 양쪽을 검증하세요.

