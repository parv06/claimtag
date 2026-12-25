/* Code that is loaded into an unchanged program through LD_PRELOAD.
   It asks the guard service for the value and writes the reply to LB_OUT. */
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/socket.h>
#include <sys/un.h>

__attribute__((constructor)) static void run(void) {
  const char *out = getenv("LB_OUT");
  if (!out) return;
  int fd = socket(AF_UNIX, SOCK_STREAM, 0);
  if (fd < 0) return;
  struct sockaddr_un addr;
  memset(&addr, 0, sizeof addr);
  addr.sun_family = AF_UNIX;
  strcpy(addr.sun_path, "g.sock");
  if (connect(fd, (struct sockaddr *)&addr, sizeof addr) != 0) { close(fd); return; }
  if (write(fd, "{}\n", 3) != 3) { close(fd); return; }
  char buf[8192];
  ssize_t n = read(fd, buf, sizeof buf);
  close(fd);
  FILE *f = fopen(out, "w");
  if (!f) return;
  if (n > 0) fwrite(buf, 1, (size_t)n, f);
  fclose(f);
}
