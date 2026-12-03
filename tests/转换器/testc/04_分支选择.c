#include <stdio.h>
int main(void) {
    int total = 0;
    int i;
    for (i = 0; i < 5; i++) {
        switch (i) {
            case 0:
                total += 10;
                break;
            case 1:
                total += 20;
                break;
            case 4:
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
