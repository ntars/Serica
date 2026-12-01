/* 矩阵运算：乘法、转置、迹、行列式、行/列和、对称判定、单位矩阵。
   矩阵一律放在篇级数组里（Serica 侧是一维列表按行展开）。 */
#include <stdio.h>

#define N 4
#define M 3

int a[N][N];
int b[N][N];
int c[N][N];
int t[N][N];
int small[M][M];
int vec[8];
int ident[N][N];

void fillA(void) {
    a[0][0] = 4; a[0][1] = 1; a[0][2] = 2; a[0][3] = 3;
    a[1][0] = 0; a[1][1] = 5; a[1][2] = 1; a[1][3] = 2;
    a[2][0] = 1; a[2][1] = 0; a[2][2] = 6; a[2][3] = 1;
    a[3][0] = 2; a[3][1] = 1; a[3][2] = 0; a[3][3] = 7;
}

void fillB(void) {
    int i = 0;
    int j = 0;
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            b[i][j] = i * N + j + 1;
            j = j + 1;
        }
        i = i + 1;
    }
}

void printMatrix(int k) {
    int i = 0;
    int j = 0;
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            if (k == 0) {
                printf("%4d", a[i][j]);
            } else if (k == 1) {
                printf("%4d", b[i][j]);
            } else if (k == 2) {
                printf("%4d", c[i][j]);
            } else {
                printf("%4d", t[i][j]);
            }
            j = j + 1;
        }
        printf("\n");
        i = i + 1;
    }
}

void multiply(void) {
    int i = 0;
    int j = 0;
    int k = 0;
    int s = 0;
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            s = 0;
            k = 0;
            while (k < N) {
                s = s + a[i][k] * b[k][j];
                k = k + 1;
            }
            c[i][j] = s;
            j = j + 1;
        }
        i = i + 1;
    }
}

void transpose(void) {
    int i = 0;
    int j = 0;
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            t[j][i] = a[i][j];
            j = j + 1;
        }
        i = i + 1;
    }
}

int trace(void) {
    int i = 0;
    int s = 0;
    while (i < N) {
        s = s + a[i][i];
        i = i + 1;
    }
    return s;
}

int rowSum(int r) {
    int j = 0;
    int s = 0;
    while (j < N) {
        s = s + a[r][j];
        j = j + 1;
    }
    return s;
}

int colSum(int col) {
    int i = 0;
    int s = 0;
    while (i < N) {
        s = s + a[i][col];
        i = i + 1;
    }
    return s;
}

int det3(void) {
    int d = 0;
    d = small[0][0] * (small[1][1] * small[2][2] - small[1][2] * small[2][1])
      - small[0][1] * (small[1][0] * small[2][2] - small[1][2] * small[2][0])
      + small[0][2] * (small[1][0] * small[2][1] - small[1][1] * small[2][0]);
    return d;
}

int isSymmetric(void) {
    int i = 0;
    int j = 0;
    i = 0;
    while (i < N) {
        j = i + 1;
        while (j < N) {
            if (a[i][j] != a[j][i]) {
                return 0;
            }
            j = j + 1;
        }
        i = i + 1;
    }
    return 1;
}

void makeIdentity(void) {
    int i = 0;
    int j = 0;
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            if (i == j) {
                ident[i][j] = 1;
            } else {
                ident[i][j] = 0;
            }
            j = j + 1;
        }
        i = i + 1;
    }
}

void printVec(int n) {
    int i = 0;
    while (i < n) {
        printf("%3d", vec[i]);
        i = i + 1;
    }
    printf("\n");
}

void bubbleVec(int n) {
    int i = 0;
    int j = 0;
    int tmp = 0;
    i = 0;
    while (i < n - 1) {
        j = 0;
        while (j < n - 1 - i) {
            if (vec[j] > vec[j + 1]) {
                tmp = vec[j];
                vec[j] = vec[j + 1];
                vec[j + 1] = tmp;
            }
            j = j + 1;
        }
        i = i + 1;
    }
}

int main(void) {
    int i = 0;
    int j = 0;
    fillA();
    fillB();
    printf("A:\n");
    printMatrix(0);
    printf("B:\n");
    printMatrix(1);
    multiply();
    printf("A*B:\n");
    printMatrix(2);
    transpose();
    printf("A^T:\n");
    printMatrix(3);
    printf("trace(A) = %d\n", trace());
    i = 0;
    while (i < N) {
        printf("row %d sum = %d, col %d sum = %d\n", i, rowSum(i), i, colSum(i));
        i = i + 1;
    }
    small[0][0] = 2; small[0][1] = -1; small[0][2] = 3;
    small[1][0] = 0; small[1][1] = 4; small[1][2] = 1;
    small[2][0] = 5; small[2][1] = 2; small[2][2] = -2;
    printf("det3 = %d\n", det3());
    printf("symmetric = %d\n", isSymmetric());
    makeIdentity();
    printf("I4:\n");
    i = 0;
    while (i < N) {
        j = 0;
        while (j < N) {
            printf("%2d", ident[i][j]);
            j = j + 1;
        }
        printf("\n");
        i = i + 1;
    }
    i = 0;
    while (i < 8) {
        vec[i] = (i * 7 + 3) % 11;
        i = i + 1;
    }
    printf("vec:  ");
    printVec(8);
    bubbleVec(8);
    printf("sorted:");
    printVec(8);
    printf("sum of diag(A^2) = %.2f\n", (double)(trace() * trace()) / 2.0);
    return 0;
}
