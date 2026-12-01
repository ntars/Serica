/* 排序与技术统计：冒泡/插入/选择排序、极值、均值、中位数、
   直方图、逆序对计数。数据放在篇级数组里，函数直接处理它。 */
#include <stdio.h>

#define SIZE 16

int data[SIZE];
int backup[SIZE];
int freq[10];

/* 冒泡排序：稳定，原地 */
void bubbleSort(int n) {
    int i = 0;
    int j = 0;
    int tmp = 0;
    int swaps = 0;
    while (i < n - 1) {
        j = 0;
        while (j < n - 1 - i) {
            if (data[j] > data[j + 1]) {
                tmp = data[j];
                data[j] = data[j + 1];
                data[j + 1] = tmp;
                swaps = swaps + 1;
            }
            j = j + 1;
        }
        i = i + 1;
    }
    printf("bubbleSort: swaps=%d\n", swaps);
}

/* 插入排序：在 backup 上做，升序 */
void insertionSort(int n) {
    int i = 1;
    int j = 0;
    int key = 0;
    while (i < n) {
        key = backup[i];
        j = i - 1;
        while (j >= 0 && backup[j] > key) {
            backup[j + 1] = backup[j];
            j = j - 1;
        }
        backup[j + 1] = key;
        i = i + 1;
    }
}

/* 选择排序：打印每一轮的最小值位置 */
void selectionSort(int n) {
    int i = 0;
    int j = 0;
    int minIdx = 0;
    int tmp = 0;
    while (i < n - 1) {
        minIdx = i;
        j = i + 1;
        while (j < n) {
            if (data[j] < data[minIdx]) {
                minIdx = j;
            }
            j = j + 1;
        }
        if (minIdx != i) {
            tmp = data[i];
            data[i] = data[minIdx];
            data[minIdx] = tmp;
        }
        i = i + 1;
    }
}

int findMin(int n) {
    int i = 1;
    int m = data[0];
    while (i < n) {
        if (data[i] < m) {
            m = data[i];
        }
        i = i + 1;
    }
    return m;
}

int findMax(int n) {
    int i = 1;
    int m = data[0];
    while (i < n) {
        if (data[i] > m) {
            m = data[i];
        }
        i = i + 1;
    }
    return m;
}

int sumOf(int n) {
    int i = 0;
    int s = 0;
    while (i < n) {
        s = s + data[i];
        i = i + 1;
    }
    return s;
}

double meanOf(int n) {
    return (double)sumOf(n) / (double)n;
}

int countAbove(int n, int limit) {
    int i = 0;
    int c = 0;
    while (i < n) {
        if (data[i] > limit) {
            c = c + 1;
        }
        i = i + 1;
    }
    return c;
}

int inversions(int n) {
    int i = 0;
    int j = 0;
    int c = 0;
    while (i < n) {
        j = i + 1;
        while (j < n) {
            if (backup[i] > backup[j]) {
                c = c + 1;
            }
            j = j + 1;
        }
        i = i + 1;
    }
    return c;
}

void printData(int n) {
    int i = 0;
    while (i < n) {
        printf("%4d", data[i]);
        i = i + 1;
    }
    printf("\n");
}

void printBackup(int n) {
    int i = 0;
    while (i < n) {
        printf("%4d", backup[i]);
        i = i + 1;
    }
    printf("\n");
}

void histogram(int n) {
    int i = 0;
    int bucket = 0;
    i = 0;
    while (i < 10) {
        freq[i] = 0;
        i = i + 1;
    }
    i = 0;
    while (i < n) {
        bucket = data[i] / 10;
        if (bucket > 9) {
            bucket = 9;
        }
        if (bucket < 0) {
            bucket = 0;
        }
        freq[bucket] = freq[bucket] + 1;
        i = i + 1;
    }
    i = 0;
    while (i < 10) {
        if (freq[i] > 0) {
            printf("%2d-%2d: %2d ", i * 10, i * 10 + 9, freq[i]);
            bucket = 0;
            while (bucket < freq[i]) {
                printf("*");
                bucket = bucket + 1;
            }
            printf("\n");
        }
        i = i + 1;
    }
}

void median(int n) {
    if (n % 2 == 1) {
        printf("median = %d\n", data[n / 2]);
    } else {
        printf("median = %.2f\n", ((double)data[n / 2 - 1] + (double)data[n / 2]) / 2.0);
    }
}

void report(int n) {
    printf("--- report ---\n");
    printf("n        = %d\n", n);
    printf("min      = %d\n", findMin(n));
    printf("max      = %d\n", findMax(n));
    printf("sum      = %d\n", sumOf(n));
    printf("mean     = %.4f\n", meanOf(n));
    printf("above 50 = %d\n", countAbove(n, 50));
    median(n);
}

int main(void) {
    int i = 0;
    int raw[16] = {42, 7, 19, 88, 3, 61, 25, 74, 90, 11, 56, 33, 68, 5, 99, 47};
    i = 0;
    while (i < SIZE) {
        data[i] = raw[i];
        backup[i] = raw[i];
        i = i + 1;
    }
    printf("raw:\n");
    printData(SIZE);
    insertionSort(SIZE);
    printf("insertion:\n");
    printBackup(SIZE);
    printf("inversions = %d\n", inversions(SIZE));
    bubbleSort(SIZE);
    printf("bubble:\n");
    printData(SIZE);
    selectionSort(SIZE);
    printf("selection:\n");
    printData(SIZE);
    report(SIZE);
    printf("histogram:\n");
    histogram(SIZE);
    i = 0;
    while (i < SIZE - 1) {
        if (data[i] > data[i + 1]) {
            printf("not sorted at %d\n", i);
        }
        i = i + 1;
    }
    printf("done\n");
    return 0;
}
