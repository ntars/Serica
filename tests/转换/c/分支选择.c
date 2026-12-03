/* switch：Serica 的匹配段（句式 12）与 C 的 break 结尾 case 同形 */
#include <stdio.h>

int main(void) {
    int total = 0;
    int i;
    for (i = 0; i < 6; i++) {
        switch (i) {
            case 0:
                total += 10;
                break;
            case 2:
                total += 20;
                break;
            case 5:
                total += 30;
                break;
            default:
                total += 1;
                break;
        }
    }
    printf("%d\n", total);
    return 0;
}
