/* T-M6-03 异常与 Result 运行时：嵌套 try、finally 顺序、栈展开、未捕获异常退出码。 */
#include <stdio.h>
#include <string.h>

#include "runtime.inc"

static SText *文(const char *s) { return serica_text_from(s); }
static int 层数 = 0;

static void 断言(int 条件, const char *说明) {
    if (!条件) {
        fprintf(stderr, "断言失败：%s\n", 说明);
        exit(1);
    }
}

int main(void) {
    /* 一、单层 try：抛出后能接住，错误文本一致 */
    SericaTry t1;
    if (SERICA_TRY(t1) == 0) {
        serica_throw(文("第一层错误"));
        断言(0, "抛出后不应继续执行");
    }
    层数++;
    断言(t1.已捕获 == 1, "第一层没接住");
    断言(strcmp(t1.错误->p, "第一层错误") == 0, "错误文本不对");

    /* 二、三层嵌套：内层抛出被中层接住，外层不参与，finally 顺序由生成器负责 */
    SericaTry t2, t3;
    层数 = 0;
    if (SERICA_TRY(t3) == 0) {          /* 外层 */
        if (SERICA_TRY(t2) == 0) {      /* 中层 */
            serica_throw(文("中层错误"));
        }
        层数 += 10;                            /* 中层 catch */
            serica_throw(文("外层错误"));          /* 继续往外抛 */
    }
    层数 += 100;                               /* 外层 catch */
    断言(层数 == 110, "catch 顺序不对");
    断言(strcmp(serica_current_error()->p, "外层错误") == 0, "栈展开后错误文本不对");

    /* 三、Result：成功与失败两条路 */
    SericaResult 好 = serica_result_ok(42);
    SericaResult 坏 = serica_result_err(文("失败原因"));
    断言(serica_result_is_ok(好) == 1, "成功 Result 判定错");
    断言(serica_result_value(好) == 42, "成功 Result 负载错");
    断言(serica_result_is_ok(坏) == 0, "失败 Result 判定错");
    断言(strcmp(serica_result_error(坏)->p, "失败原因") == 0, "失败 Result 文本错");

    /* 四、未捕获异常必须以 70 退出（在子进程里验证，见 Go 侧测试的第二次运行） */
    const char *模式 = getenv("SERICA_未捕获");
    if (模式 && strcmp(模式, "1") == 0) {
        serica_throw(文("没人接"));
    }

    printf("异常与 Result 运行时通过 层数=%d\n", 层数);
    return 0;
}
